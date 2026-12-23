package gateway

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// 在自己的会话里找内容，以及一个助手的资料库（它在各个会话里交出来的文件）。
// 两样都只看已经存下来的会话，不碰主机；网页和会话入口用的是同一份，各看各自那个人的。

const (
	maxFind     = 100 // 要找的内容最长多少个字
	maxLibrary  = 300 // 资料库最多列多少个文件
	findBefore  = 16  // 命中的地方前面、后面各带多少个字
	findAfter   = 80
	findOnTitle = -1 // 只有标题里有
)

// chatHit 是找到的一个会话：最近一处在第几条、谁说的，一共几处。
type chatHit struct {
	Turn int    `json:"turn"`
	Who  string `json:"who"` // 哪个助手说的（peerKey），空是自己说的
	Text string `json:"text"`
	N    int    `json:"n"`
}

// chatBodies 读出一个人的会话全文，最近的在前。like 不为空时先让数据库筛一遍；keep 不为空时解析之前先看一眼原文，用不上的不解析。
func (s *Server) chatBodies(user, like string, keep func(body string) bool) ([]*agentChat, error) {
	q, args := `SELECT body FROM agent_chats WHERE user = ?`, []any{user}
	if like != "" {
		q, args = q+` AND body LIKE ? ESCAPE '!'`, append(args, like)
	}
	rows, err := s.DB.Query(q+` ORDER BY updated_at DESC LIMIT ?`, append(args, maxChats)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*agentChat
	for rows.Next() {
		var b string
		c := &agentChat{}
		if rows.Scan(&b) == nil && (keep == nil || keep(b)) && json.Unmarshal([]byte(b), c) == nil && c.V == 1 {
			out = append(out, c)
		}
	}
	return out, rows.Err()
}

// foldIndex 找 sub 在 s 里第一次出现的位置（按字算），不分大小写；没有就是 -1。sub 已经是小写。
func foldIndex(s, sub []rune) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if slices.EqualFunc(s[i:i+len(sub)], sub, func(a, b rune) bool { return a == b || unicode.ToLower(a) == b }) {
			return i
		}
	}
	return -1
}

func (c *agentChat) find(word []rune) (chatHit, bool) {
	hit := chatHit{Turn: findOnTitle}
	look := func(turn int, who, text string) {
		r := []rune(text)
		i := foldIndex(r, word)
		if i < 0 {
			return
		}
		if hit.N++; hit.N > 1 {
			return
		}
		from, to := max(0, i-findBefore), min(len(r), i+len(word)+findAfter)
		hit.Turn, hit.Who, hit.Text = turn, who, strings.Join(strings.Fields(string(r[from:to])), " ")
		if from > 0 {
			hit.Text = "…" + hit.Text
		}
	}
	for i := len(c.Turns) - 1; i >= 0; i-- {
		for _, r := range c.Turns[i].Replies {
			look(i, peerKey(r.Host, r.Kind, r.Profile), r.Text)
		}
		look(i, "", c.Turns[i].Text)
	}
	return hit, hit.N > 0 || foldIndex([]rune(c.Title), word) >= 0
}

func (s *Server) agentChatFind(w http.ResponseWriter, r *http.Request) {
	word := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	if word == "" || utf8.RuneCountInString(word) > maxFind {
		writeErr(w, 400, "要找的内容不能为空，也不能太长")
		return
	}
	// 库里存的是 JSON，先照它的写法转义再比。SQLite 的 LIKE 只对英文字母不分大小写，
	// 别的有大小写的字母（Ü、É）换成匹配任意一个字的 _：这里只是先筛一遍，准不准由 find 定。
	b, _ := json.Marshal(word)
	like := "%" + strings.Map(func(r rune) rune {
		if r >= utf8.RuneSelf && unicode.ToUpper(r) != unicode.ToLower(r) {
			return '_'
		}
		return r
	}, strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(string(b[1:len(b)-1]))) + "%"
	list, err := s.chatBodies(chatActor(r).ID, like, nil)
	if err != nil {
		fail(w, err)
		return
	}
	linked := linkTokenOf(r) != nil
	out := []any{}
	for _, c := range list {
		hit, ok := c.find([]rune(word))
		if !ok {
			continue
		}
		if linked {
			out = append(out, struct {
				linkBrief
				chatHit
			}{linkBriefOf(c.brief()), hit})
		} else {
			out = append(out, struct {
				chatBrief
				chatHit
			}{c.brief(), hit})
		}
	}
	writeJSON(w, 200, map[string]any{"chats": out})
}

// madeFile 是资料库里的一个文件：谁在哪个会话的第几条里交出来的。内容照旧从那条回复取（agentChatFile）。
type madeFile struct {
	Chat    string    `json:"chat"`
	Title   string    `json:"title"`
	Turn    int       `json:"turn"`
	At      time.Time `json:"at"`
	Host    string    `json:"host"`
	Kind    string    `json:"kind"`
	Profile string    `json:"profile,omitempty"`
	Path    string    `json:"path"`
}

// agentLibrary 列出一个助手（key 是它的 peerKey）在各个会话里交出来的文件，新的在前，同一个文件只列最近那次。
// key 有几个时是群聊：只算正好由这几个组成的会话。
func (s *Server) agentLibrary(w http.ResponseWriter, r *http.Request) {
	keys := r.URL.Query()["key"]
	if len(keys) == 0 || len(keys) > maxChatPeers {
		writeErr(w, 400, "至少选一个助手，最多 20 个")
		return
	}
	list, err := s.chatBodies(chatActor(r).ID, "", mayHaveFile)
	if err != nil {
		fail(w, err)
		return
	}
	out := []madeFile{}
	for _, c := range list {
		if len(keys) > 1 && (len(c.Peers) != len(keys) || slices.ContainsFunc(c.Peers, func(p chatPeer) bool { return !slices.Contains(keys, p.key()) })) {
			continue
		}
		turns := c.withFiles().Turns
		for i := len(turns) - 1; i >= 0; i-- {
			for _, x := range turns[i].Replies {
				if !slices.Contains(keys, peerKey(x.Host, x.Kind, x.Profile)) {
					continue
				}
				for _, p := range x.Files {
					out = append(out, madeFile{c.ID, c.Title, i, turns[i].At, x.Host, x.Kind, x.Profile, p})
				}
			}
		}
	}
	// 先按交出来的时间排好再去重：会话是按最近更新列的，旧会话后来又说过话也不能让它的旧文件盖掉新的。
	slices.SortStableFunc(out, func(a, b madeFile) int { return b.At.Compare(a.At) })
	seen := map[string]bool{}
	out = slices.DeleteFunc(out, func(f madeFile) bool {
		key := peerKey(f.Host, f.Kind, f.Profile) + "\x00" + f.Path
		old := seen[key]
		seen[key] = true
		return old
	})
	writeJSON(w, 200, map[string]any{"files": out[:min(len(out), maxLibrary)]})
}
