package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/tsienwan/hostower/internal/auth"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/risk"
)

type chatRes struct {
	Chat     agentChat
	Requests []*kernel.Request
	Error    string
}

func chatPost(s *Server, body any) (*httptest.ResponseRecorder, chatRes) {
	b, _ := json.Marshal(body)
	w := httptest.NewRecorder()
	s.agentChatSend(w, asOwner(httptest.NewRequest("POST", "/api/v1/agents/chats", bytes.NewReader(b))))
	var res chatRes
	json.Unmarshal(w.Body.Bytes(), &res)
	return w, res
}

func chatRead(t *testing.T, s *Server, id string) agentChat {
	t.Helper()
	r := asOwner(httptest.NewRequest("GET", "/api/v1/agents/chats/"+id, nil))
	r.SetPathValue("id", id)
	w := httptest.NewRecorder()
	s.agentChatGet(w, r)
	var c agentChat
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &c) != nil {
		t.Fatalf("读会话：%d %s", w.Code, w.Body.String())
	}
	return c
}

func chatApprove(t *testing.T, s *Server, reqs []*kernel.Request) {
	t.Helper()
	for _, q := range reqs {
		if _, err := s.Kernel.Approve(context.Background(), q.ID, testOwner, kernel.Proof{Digest: q.Digest, Reauthed: true, Typed: q.Confirm}); err != nil {
			t.Fatal(err)
		}
		waitState(t, s, q.ID, kernel.StateDone)
	}
}

func peers(list ...string) []chatPeer {
	var out []chatPeer
	for _, x := range list {
		h, k, _ := strings.Cut(x, "/")
		out = append(out, chatPeer{Host: h, Kind: k, Dir: "/srv/app"})
	}
	return out
}

// 预览：每种助手的命令写法和等级。
func TestChatCommands(t *testing.T) {
	s := appSetup(t)
	preview := func(kind string, write bool) (risk.Level, string) {
		t.Helper()
		w, _ := chatPost(s, map[string]any{"peers": peers("web-1/" + kind), "text": "看看 nginx 配置 'x'; reboot", "write": write, "preview": true})
		var pv struct {
			Level   risk.Level
			Targets []struct{ Command string }
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &pv) != nil || len(pv.Targets) != 1 {
			t.Fatalf("%s 预览：%d %s", kind, w.Code, w.Body.String())
		}
		return pv.Level, pv.Targets[0].Command
	}
	for _, c := range []struct {
		kind        string
		write       bool
		level       risk.Level
		has, hasNot string
	}{
		{"claude", false, risk.L1, "claude -p ", "--permission-mode"},
		{"claude", true, risk.L1, "--permission-mode acceptEdits", ""},
		{"codex", false, risk.L1, "--sandbox read-only", ""},
		{"codex", true, risk.L1, "-c approvals_reviewer=user --sandbox workspace-write", ""},
		// Antigravity CLI 不写模式就是自己改文件、跑命令，所以两种情况都要明写。
		{"agy", false, risk.L1, "--mode plan", ""},
		{"agy", true, risk.L1, "--mode accept-edits", ""},
	} {
		l, cmd := preview(c.kind, c.write)
		if l != c.level || !strings.HasPrefix(cmd, "cd /srv/app && ") || !strings.Contains(cmd, c.has) || c.hasNot != "" && strings.Contains(cmd, c.hasNot) {
			t.Errorf("%s（write=%v）：%s %s", c.kind, c.write, l, cmd)
		}
	}
	var n int
	if s.DB.QueryRow(`SELECT COUNT(*) FROM agent_chats`).Scan(&n); n != 0 {
		t.Fatal("预览不应该留下会话")
	}
}

// 两台主机上的 Claude 各自回答，汇总，再接着聊：回复存在会话里，前文只带自己说过的和汇总。
func TestChatConversation(t *testing.T) {
	s := appSetup(t)
	w, res := chatPost(s, map[string]any{"peers": peers("web-1/claude", "web-2/claude", "web-1/codex"), "text": "看看这台主机的负载"})
	if w.Code != 200 || len(res.Requests) != 2 || len(res.Chat.Turns) != 1 || len(res.Chat.Turns[0].Replies) != 3 {
		t.Fatalf("发消息：%d %s", w.Code, w.Body.String())
	}
	id := res.Chat.ID
	if res.Requests[0].Snippet != "agent:claude" || len(res.Requests[0].Targets) != 2 || res.Requests[1].Snippet != "agent:codex" {
		t.Fatalf("请求不对：%+v", res.Requests)
	}
	if res.Chat.Turns[0].Replies[0].State != "pending" {
		t.Fatalf("还没批准时应该是等批准：%+v", res.Chat.Turns[0].Replies)
	}
	// 上一条还没回复完，不能再发，也不能汇总。
	if w, _ := chatPost(s, map[string]any{"chat": id, "text": "还有呢"}); w.Code != 409 {
		t.Fatalf("没回复完应该是 409：%d", w.Code)
	}
	chatApprove(t, s, res.Requests)
	c := chatRead(t, s, id)
	for _, r := range c.Turns[0].Replies {
		if r.State != "ok" || !strings.Contains(r.Text, r.Host+" 整体正常") || strings.Contains(r.Text, "tokens used") || strings.Count(r.Text, "整体正常") != 1 || r.End == nil {
			t.Fatalf("回复不对：%+v", r)
		}
	}

	w, sum := chatPost(s, map[string]any{"chat": id, "text": "对比一下", "summary": "web-1/claude"})
	if w.Code != 200 || len(sum.Requests) != 1 || len(sum.Requests[0].Targets) != 1 {
		t.Fatalf("汇总：%d %s", w.Code, w.Body.String())
	}
	if cmd := sum.Requests[0].Targets[0].Command; !strings.Contains(cmd, "## web-2（Claude Code）") || !strings.Contains(cmd, "## web-1（Codex CLI）") || !strings.Contains(cmd, "web-2 整体正常") {
		t.Fatalf("汇总没带上各台的回复：%s", cmd)
	}
	chatApprove(t, s, sum.Requests)

	w, next := chatPost(s, map[string]any{"chat": id, "text": "那要不要清理日志？"})
	if w.Code != 200 || len(next.Requests) != 2 {
		t.Fatalf("接着聊：%d %s", w.Code, w.Body.String())
	}
	for _, q := range next.Requests {
		for _, tg := range q.Targets {
			cmd := tg.Command
			if !strings.Contains(cmd, "我：看看这台主机的负载") || !strings.Contains(cmd, tg.Host+" 整体正常") || !strings.Contains(cmd, "一致的地方") || !strings.Contains(cmd, "我现在说：\n那要不要清理日志？") {
				t.Errorf("前文不对：%s", cmd)
			}
			// 群聊里看得到别人说了什么，也写明是谁说的、自己是谁。
			if tg.Host == "web-2" && (!strings.Contains(cmd, "「Claude Code（web-1）」：") || !strings.Contains(cmd, "web-1 整体正常") || !strings.Contains(cmd, "你是「Claude Code（web-2）」")) {
				t.Errorf("群聊里应该看得到别人说的：%s", cmd)
			}
		}
	}
	// 取消以后马上能接着发。
	for _, q := range next.Requests {
		if _, err := s.Kernel.Cancel(context.Background(), q.ID, testOwner); err != nil {
			t.Fatal(err)
		}
	}
	if c = chatRead(t, s, id); c.Turns[2].Replies[0].State != "cancelled" {
		t.Fatalf("取消以后：%+v", c.Turns[2].Replies)
	}

	// 请求不在内核里了（面板重启后只带回最近的），回复还在。
	if _, err := s.DB.Exec(`UPDATE requests SET id = id || '-x', body = '{}'`); err != nil {
		t.Fatal(err)
	}
	if c = chatRead(t, s, id); !strings.Contains(c.Turns[0].Replies[1].Text, "web-2 整体正常") {
		t.Fatal("回复没有存进会话")
	}
}

// 会话按用户分开；删除要写审计；不合法的参数都拒绝。
func TestChatAccess(t *testing.T) {
	s := appSetup(t)
	_, res := chatPost(s, map[string]any{"peers": peers("web-1/claude"), "text": "看看负载"})
	id := res.Chat.ID
	list := func(r *http.Request) []chatBrief {
		w := httptest.NewRecorder()
		s.agentChatList(w, r)
		var v struct{ Chats []chatBrief }
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &v) != nil {
			t.Fatalf("列表：%d %s", w.Code, w.Body.String())
		}
		return v.Chats
	}
	if l := list(asOwner(httptest.NewRequest("GET", "/", nil))); len(l) != 1 || l[0].ID != id || l[0].Title != "看看负载" || len(l[0].Open) != 1 {
		t.Fatalf("自己的列表：%+v", l)
	}
	other := func() *http.Request {
		r := httptest.NewRequest("GET", "/", nil)
		r.SetPathValue("id", id)
		return r.WithContext(context.WithValue(r.Context(), ctxKey{}, &auth.Session{User: &auth.User{ID: "u2", Name: "bob", Role: "operator"}}))
	}
	if l := list(other()); len(l) != 0 {
		t.Fatalf("别人看到了：%+v", l)
	}
	for name, h := range map[string]http.HandlerFunc{"读": s.agentChatGet, "删": s.agentChatDelete} {
		w := httptest.NewRecorder()
		if h(w, other()); w.Code != 404 {
			t.Errorf("别人%s：%d", name, w.Code)
		}
	}
	chatApprove(t, s, res.Requests)
	if l := list(asOwner(httptest.NewRequest("GET", "/", nil))); len(l[0].Open) != 0 || l[0].Bad {
		t.Fatalf("回复完以后：%+v", l)
	}
	r := asOwner(httptest.NewRequest("DELETE", "/", nil))
	r.SetPathValue("id", id)
	w := httptest.NewRecorder()
	if s.agentChatDelete(w, r); w.Code != 204 {
		t.Fatalf("删除：%d %s", w.Code, w.Body.String())
	}
	recs, err := s.Kernel.Audit().List(context.Background(), 0, 50)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, x := range recs {
		if b := string(x.Body); strings.Contains(b, `"type":"agents.chat"`) && strings.Contains(b, "看看负载") {
			n++
		}
	}
	if n != 1 || len(list(asOwner(httptest.NewRequest("GET", "/", nil)))) != 0 {
		t.Fatalf("删除以后：审计 %d 条", n)
	}

	for name, body := range map[string]map[string]any{
		"不认识的助手":       {"peers": peers("web-1/gemini"), "text": "x"},
		"没有的主机":        {"peers": peers("nope/claude"), "text": "x"},
		"没选助手":         {"text": "x"},
		"重复":           {"peers": peers("web-1/claude", "web-1/claude"), "text": "x"},
		"空消息":          {"peers": peers("web-1/claude"), "text": "  "},
		"太长":           {"peers": peers("web-1/claude"), "text": strings.Repeat("x", maxAgentPrompt+1)},
		"相对路径":         {"peers": []chatPeer{{Host: "web-1", Kind: "claude", Dir: "srv"}}, "text": "x"},
		"主 Agent 选了两个": {"peers": peers("web-1/claude", "web-2/claude"), "lead": true, "text": "x"},
		"没有的会话":        {"chat": id, "text": "x"},
		"没有可汇总的":       {"peers": peers("web-1/claude"), "text": "x", "summary": "web-1/claude"},
	} {
		if w, _ := chatPost(s, body); w.Code < 400 {
			t.Errorf("%s：应该被拒绝，实际 %d", name, w.Code)
		}
	}
}

// 前文有上限，优先留最近的；跑了一半失败的也告诉助手。
func TestChatPrompt(t *testing.T) {
	p := chatPeer{Host: "web-1", Kind: "claude"}
	c := &agentChat{}
	if got := chatPrompt(c, p, "你好", nil); got != "你好" {
		t.Fatalf("第一条不应该加东西：%q", got)
	}
	add := func(q, a, state string) {
		c.Turns = append(c.Turns, chatTurn{At: time.Now(), Text: q, Replies: []chatReply{{Host: "web-1", Kind: "claude", State: state, Text: a}}})
	}
	for i := 0; i < 20; i++ {
		add("第"+string(rune('A'+i))+"问", strings.Repeat("长", 1500), "ok")
	}
	add("被拒绝的", "", "denied")
	add("最后一问", "做到一半", "failed")
	got := chatPrompt(c, p, "继续", nil)
	if len(got) > maxPastTotal+1024 || !strings.Contains(got, "更早的省略了") || strings.Contains(got, "第A问") || !strings.Contains(got, "第T问") {
		t.Errorf("前文没有按上限留最近的：%d 字节", len(got))
	}
	if strings.Contains(got, "被拒绝的") || !strings.Contains(got, "你（没有答完就中断了）：做到一半") || !strings.HasSuffix(got, "我现在说：\n继续") {
		t.Errorf("结尾不对：%s", got[len(got)-200:])
	}
}

// 模型和思考强度跟着每条消息走：进命令、存在会话里；几种助手一起问时不能指定同一个模型。
func TestChatTune(t *testing.T) {
	s := appSetup(t)
	w, res := chatPost(s, map[string]any{"peers": peers("web-1/claude", "web-2/claude"), "text": "看看负载", "model": "opus", "effort": "high"})
	if w.Code != 200 || len(res.Requests) != 1 || !strings.Contains(res.Requests[0].Targets[1].Command, " --model opus --effort high") {
		t.Fatalf("发消息：%d %s", w.Code, w.Body.String())
	}
	if c := chatRead(t, s, res.Chat.ID); c.Turns[0].Model != "opus" || c.Turns[0].Effort != "high" {
		t.Fatalf("没有存下来：%+v", c.Turns[0])
	}
	if w, _ := chatPost(s, map[string]any{"peers": peers("web-1/claude", "web-1/codex"), "text": "x", "model": "opus"}); w.Code != 400 {
		t.Fatalf("两种助手指定同一个模型应该被拒绝：%d", w.Code)
	}
	if w, _ := chatPost(s, map[string]any{"peers": peers("web-1/claude", "web-1/codex"), "text": "x", "effort": "low", "preview": true}); w.Code != 200 {
		t.Fatalf("思考强度可以一起设：%d %s", w.Code, w.Body.String())
	}
	if w, _ := chatPost(s, map[string]any{"peers": peers("web-1/claude"), "text": "x", "effort": "turbo"}); w.Code != 400 {
		t.Fatalf("没有的档位应该被拒绝：%d", w.Code)
	}
}

// 从回复里认出图片和文档的路径。
func TestReplyFiles(t *testing.T) {
	for name, c := range map[string]struct {
		text     string
		relative bool
		want     string
	}{
		"中文冒号后面":  {"截图已保存到： /opt/data/cache/scratch/google.png\n大小约 35KB", false, "/opt/data/cache/scratch/google.png"},
		"紧跟着标点":   {"看 /a/b.png。还有（/a/c.PDF）、/a/d.pptx.", false, "/a/b.png /a/c.PDF /a/d.pptx"},
		"反引号里有空格": {"保存为 `/srv/My Report.pdf`", false, "/srv/My Report.pdf"},
		"图片语法和前缀": {"![图](/a/x.webp) MEDIA:/a/y.jpg 截图:/a/z.gif file:///a/w.png", false, "/a/x.webp /a/y.jpg /a/z.gif /a/w.png"},
		"网址不算":    {"https://example.com/a.png 和 http://example.com/b.pdf", true, ""},
		"别的扩展名不算": {"/a/b.pngx /a/c.md5 /a/d.png.bak *.png /etc/nginx/nginx.conf /a/.png", true, ""},
		"重复的只算一次": {"/a/b.png 和 /a/b.png", false, "/a/b.png"},
		"相对路径":    {"out/shot.png、README.md、../x.png、~/y.png", true, "out/shot.png"},
		"容器里不认相对": {"out/shot.png", false, ""},
	} {
		if got := strings.Join(replyFiles(c.text, c.relative), " "); got != c.want {
			t.Errorf("%s：%q，应该是 %q", name, got, c.want)
		}
	}
	if n := len(replyFiles(strings.Repeat("/a/b.png ", 3)+strings.Join(func() (l []string) {
		for i := range 40 {
			l = append(l, "/a/"+strings.Repeat("x", i+1)+".png")
		}
		return
	}(), " "), false)); n != maxReplyFiles {
		t.Errorf("最多 %d 个，实际 %d", maxReplyFiles, n)
	}
}

// 粗看用的扩展名开头和正则认的扩展名要对得上：正则认得的每一种，粗看都不能漏，不分大小写。
func TestFileHints(t *testing.T) {
	n := 0
	for _, x := range strings.Split(strings.TrimSuffix(strings.TrimPrefix(fileExts, "(?:"), ")"), "|") {
		all := []string{strings.ReplaceAll(x, "?", "")}
		if i := strings.IndexByte(x, '?'); i > 0 {
			all = append(all, x[:i-1]+x[i+1:]) // jpe?g：有没有问号前面那个字母都算
		}
		for _, ext := range all {
			n++
			for _, e := range []string{ext, strings.ToUpper(ext), strings.ToUpper(ext[:1]) + ext[1:]} {
				text := "存好了。看第 1.2 版：/srv/a.b/报告." + e
				body, _ := json.Marshal(text)
				if got := replyFiles(text, false); len(got) != 1 || !strings.HasSuffix(got[0], "."+e) || !mayHaveFile(string(body)) {
					t.Errorf(".%s 没认出来：%q", e, got)
				}
			}
		}
	}
	if n != 16 {
		t.Errorf("一共 %d 种扩展名，用例没展开对", n)
	}
	for _, text := range []string{"", ".", "都正常。", "看 nginx.conf 和 example.com，负载 0.42", "结尾是点.", "a.pn", "png pdf"} {
		if mayHaveFile(text) || replyFiles(text, true) != nil {
			t.Errorf("%q 里没有文件", text)
		}
	}
}

// 找资料库时，没提到任何文件的会话不解析；搜索照样看全部。
func TestLibrarySkipsPlainChats(t *testing.T) {
	s := appSetup(t)
	for i, text := range []string{"磁盘正常，负载 0.42。", "报告在 /srv/a/报告.PDF"} {
		c := agentChat{V: 1, ID: fmt.Sprintf("ch-%016d", i), Peers: peers("web-1/claude"), At: time.Now(), Turns: []chatTurn{{At: time.Now(), Text: "看看", Replies: []chatReply{{Host: "web-1", Kind: "claude", State: "ok", Text: text}}}}}
		if err := s.chatSave("u1", &c); err != nil {
			t.Fatal(err)
		}
	}
	made, err := s.chatBodies("u1", "", mayHaveFile)
	if err != nil || len(made) != 1 || made[0].withFiles().Turns[0].Replies[0].Files[0] != "/srv/a/报告.PDF" {
		t.Fatalf("只该留下有文件的那个：%+v %v", made, err)
	}
	if all, err := s.chatBodies("u1", "", nil); err != nil || len(all) != 2 {
		t.Fatalf("不筛的时候一个都不能少：%d %v", len(all), err)
	}
}

// 会话里的文件：只能取这条回复提到的，别人的会话、没提到的路径、凭据都拿不到；每次都写审计。容器版取容器里的。
func TestChatFile(t *testing.T) {
	s := appSetup(t)
	for _, p := range []chatPeer{{Host: "web-1", Kind: "claude", Dir: "/srv/app"}, {Host: "web-1", Kind: "hermes", Container: "hermes"}} {
		_, res := chatPost(s, map[string]any{"peers": []chatPeer{p}, "text": "打开首页截个图"})
		chatApprove(t, s, res.Requests)
		c := chatRead(t, s, res.Chat.ID)
		if f := c.Turns[0].Replies[0].Files; len(f) != 1 || f[0] != "/tmp/home-page.png" {
			t.Fatalf("%s：没认出图片：%+v", p.Kind, c.Turns[0].Replies[0])
		}
		var body string
		if s.DB.QueryRow(`SELECT body FROM agent_chats WHERE id = ?`, c.ID).Scan(&body); strings.Contains(body, `"files"`) {
			t.Error("文件列表不该存进会话")
		}
		get := func(user, turn, path string) *httptest.ResponseRecorder {
			r := asOwner(httptest.NewRequest("GET", "/?turn="+turn+"&host=web-1&kind="+p.Kind+"&path="+url.QueryEscape(path), nil))
			if user != "" {
				r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, &auth.Session{User: &auth.User{ID: user, Name: user, Role: "operator"}}))
			}
			r.SetPathValue("id", c.ID)
			w := httptest.NewRecorder()
			s.agentChatFile(w, r)
			return w
		}
		if w := get("", "0", "/tmp/home-page.png"); w.Code != 200 || !strings.HasPrefix(w.Body.String(), "\x89PNG") || !strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment") {
			t.Fatalf("%s：取图片：%d %.60s", p.Kind, w.Code, w.Body.String())
		}
		for name, w := range map[string]*httptest.ResponseRecorder{
			"别人的会话": get("u2", "0", "/tmp/home-page.png"), "没提到的": get("", "0", "/etc/hostname"), "没有的那条": get("", "9", "/tmp/home-page.png"), "负数": get("", "-1", "/tmp/home-page.png"),
		} {
			if w.Code != 404 {
				t.Errorf("%s %s：%d", p.Kind, name, w.Code)
			}
		}
		recs, err := s.Kernel.Audit().List(context.Background(), 0, 50)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, x := range recs {
			if b := string(x.Body); strings.Contains(b, `"type":"file.read"`) && strings.Contains(b, "home-page.png") {
				n++
			}
		}
		if want := map[string]int{"claude": 1, "hermes": 2}[p.Kind]; n != want {
			t.Errorf("%s：审计里有 %d 条读文件，应该是 %d", p.Kind, n, want)
		}
	}
}

// 群聊里点了名就只有它回答，别人下次也看得到这一句；列表里有最后一句；能改名、能按内容找；资料库列出交出来的文件。
func TestChatGroupFindLibrary(t *testing.T) {
	s := appSetup(t)
	w, res := chatPost(s, map[string]any{"peers": peers("web-1/claude", "web-2/claude"), "to": []string{"web-2/claude"}, "text": "只问 web-2：露营 100% 要带什么"})
	if w.Code != 200 || len(res.Requests) != 1 || len(res.Requests[0].Targets) != 1 || res.Requests[0].Targets[0].Host != "web-2" {
		t.Fatalf("点名：%d %s", w.Code, w.Body)
	}
	if cmd := res.Requests[0].Targets[0].Command; !strings.Contains(cmd, "这是一个群聊，成员有：「Claude Code（web-1）」、「Claude Code（web-2）」。你是「Claude Code（web-2）」") {
		t.Fatalf("第一条也要说明是群聊：%s", cmd)
	}
	id := res.Chat.ID
	chatApprove(t, s, res.Requests)
	c := chatRead(t, s, id)
	if len(c.Turns[0].To) != 1 || len(c.Turns[0].Replies) != 1 {
		t.Fatalf("记下点了谁：%+v", c.Turns[0])
	}
	for _, bad := range []map[string]any{{"chat": id, "text": "x", "to": []string{"web-3/claude"}}, {"chat": id, "text": "x", "to": []string{"web-1/claude", "nope"}}} {
		if w, _ := chatPost(s, bad); w.Code != 400 {
			t.Errorf("不在群里的不能点名：%d", w.Code)
		}
	}
	w, res = chatPost(s, map[string]any{"chat": id, "text": "都说说", "to": []string{"web-1/claude", "web-2/claude"}})
	if w.Code != 200 || len(res.Requests[0].Targets) != 2 || res.Chat.Turns[1].To != nil {
		t.Fatalf("全点了就是都回答：%d %s", w.Code, w.Body)
	}
	if cmd := res.Requests[0].Targets[0].Command; !strings.Contains(cmd, "我（对「Claude Code（web-2）」说）：只问 web-2") {
		t.Fatalf("没点到的也看得到：%s", cmd)
	}
	chatApprove(t, s, res.Requests)

	do := func(h http.HandlerFunc, method, path, body string) (int, map[string]any) {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.SetPathValue("id", id)
		sess := &auth.Session{User: &auth.User{ID: "u1", Name: "owner", Role: "owner"}}
		w := httptest.NewRecorder()
		h(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, sess)))
		var out map[string]any
		json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	_, list := do(s.agentChatList, "GET", "/x", "")
	if last := list["chats"].([]any)[0].(map[string]any)["last"].(string); !strings.Contains(last, "30 天以前") {
		t.Fatalf("最后一句：%q", last)
	}
	// 群名：按成员记，几个话题共用；留空就回到写成员的名字
	pair := `"peers":[{"host":"web-2","kind":"claude"},{"host":"web-1","kind":"claude"}]`
	for _, bad := range []string{`{"name":"x","peers":[{"host":"web-1","kind":"claude"}]}`, `{"name":"x","peers":[{"host":"web-1","kind":"claude"},{"host":"nope","kind":"claude"}]}`, `{"name":"` + strings.Repeat("长", 41) + `",` + pair + `}`} {
		if code, _ := do(s.agentGroupName, "PUT", "/x", bad); code != 400 {
			t.Errorf("群名不该存下：%d %s", code, bad)
		}
	}
	const both2 = "web-1/claude+web-2/claude"
	for _, x := range [][2]string{{" 露营  小队 ", "露营 小队"}, {"", ""}, {"露营队", "露营队"}} {
		if code, out := do(s.agentGroupName, "PUT", "/x", `{"name":"`+x[0]+`",`+pair+`}`); code != 200 || out["name"] != x[1] {
			t.Fatalf("起群名 %q：%d %v", x[0], code, out)
		}
		_, list := do(s.agentChatList, "GET", "/x", "")
		if got, _ := list["groups"].(map[string]any)[both2].(string); got != x[1] {
			t.Fatalf("群名 %q：%v", x[1], list["groups"])
		}
	}
	if m, err := s.chatGroups("u2"); err != nil || len(m) != 0 {
		t.Fatalf("别人看不到你起的群名：%v %v", m, err)
	}
	if code, _ := do(s.agentChatTitle, "PUT", "/x", `{"title":" "}`); code != 400 {
		t.Fatalf("空名字：%d", code)
	}
	if code, out := do(s.agentChatTitle, "PUT", "/x", `{"title":" 周末  露营 "}`); code != 200 || out["title"] != "周末 露营" {
		t.Fatalf("改名：%d %v", code, out)
	}
	for q, want := range map[string]int{"露营 100% 要": 0, "WEB-2 整体正常": 0, "周末 露": -1} {
		code, out := do(s.agentChatFind, "GET", "/x?q="+url.QueryEscape(q), "")
		hits, _ := out["chats"].([]any)
		if code != 200 || len(hits) != 1 || int(hits[0].(map[string]any)["turn"].(float64)) != want {
			t.Fatalf("找 %q：%d %v", q, code, out)
		}
	}
	for _, q := range []string{"没说过的", "100_", "\""} {
		if _, out := do(s.agentChatFind, "GET", "/x?q="+url.QueryEscape(q), ""); len(out["chats"].([]any)) != 0 {
			t.Fatalf("%q 不该找到：%v", q, out)
		}
	}
	// 英文以外有大小写的字母也不分大小写：数据库的 LIKE 认不出 Ü 和 ü 是一个字。
	umlaut := chatRead(t, s, id)
	umlaut.Turns[1].Text = "都说说：Übersicht"
	if err := s.chatSave("u1", &umlaut); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"Übersicht", "übersicht", "ÜBER"} {
		if _, out := do(s.agentChatFind, "GET", "/x?q="+url.QueryEscape(q), ""); len(out["chats"].([]any)) != 1 {
			t.Fatalf("找 %q：%v", q, out)
		}
	}
	if code, _ := do(s.agentChatFind, "GET", "/x?q=", ""); code != 400 {
		t.Fatalf("空的：%d", code)
	}

	c.Turns[0].Replies[0].Text = "做好了：/srv/app/out/清单.pdf"
	c.Turns = append(c.Turns, c.Turns[0])
	if err := s.chatSave("u1", &c); err != nil {
		t.Fatal(err)
	}
	both := "/x?key=" + url.QueryEscape("web-1/claude") + "&key=" + url.QueryEscape("web-2/claude")
	for path, want := range map[string]int{"/x?key=web-2/claude": 1, "/x?key=web-1/claude": 0, both: 1, "/x?key=web-2/claude&key=web-1/codex": 0} {
		code, out := do(s.agentLibrary, "GET", path, "")
		files, _ := out["files"].([]any)
		if code != 200 || len(files) != want {
			t.Fatalf("资料库 %s：%d %v", path, code, out)
		}
		if want == 1 && (files[0].(map[string]any)["path"] != "/srv/app/out/清单.pdf" || files[0].(map[string]any)["turn"].(float64) != 1) {
			t.Fatalf("同一个文件只列最近那次：%v", files)
		}
	}

	// 旧话题里交过同一个文件，后来又说过话：排在前面的是它，但资料库列的还是新交出来的那份
	old := c
	old.ID, old.Turns = "ch-00000000000000ee", []chatTurn{c.Turns[0], {At: c.Turns[1].At.Add(time.Hour), Text: "还在吗"}}
	old.Turns[0].At = c.Turns[0].At.Add(-time.Hour)
	if err := s.chatSave("u1", &old); err != nil {
		t.Fatal(err)
	}
	_, out := do(s.agentLibrary, "GET", "/x?key=web-2/claude", "")
	if files, _ := out["files"].([]any); len(files) != 1 || files[0].(map[string]any)["chat"] != c.ID {
		t.Fatalf("同一个文件只列最近交出来的：%v", out)
	}
	id = old.ID
	if code, _ := do(s.agentChatDelete, "DELETE", "/x", ""); code != 204 {
		t.Fatalf("删除：%d", code)
	}

	// 最后一个话题删掉，群名也跟着去掉
	other := c
	other.ID = "ch-00000000000000ff"
	if err := s.chatSave("u1", &other); err != nil {
		t.Fatal(err)
	}
	for _, x := range []struct{ id, want string }{{other.ID, "露营队"}, {c.ID, ""}} {
		id = x.id
		if code, _ := do(s.agentChatDelete, "DELETE", "/x", ""); code != 204 {
			t.Fatalf("删除 %s：%d", x.id, code)
		}
		if m, _ := s.chatGroups("u1"); m[both2] != x.want {
			t.Fatalf("删除 %s 以后的群名：%v", x.id, m)
		}
	}
}
