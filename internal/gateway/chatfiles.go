package gateway

import (
	"errors"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/tsienwan/hostower/internal/executor"
	"github.com/tsienwan/hostower/internal/kernel"
)

// 会话里的图片和文档：助手常把截图、PPT、报告存成文件，回复里只写一个路径。页面从回复里认出这些路径，
// 图片直接显示，文档点开就能看，不用再去主机上找。
//   - 只认回复里真的写了的路径，别的路径不给取；取的是写这条回复的助手所在的那台主机（容器版取它容器里的）。
//   - 取文件走内核的“读文件”：私钥和凭据照旧拒绝，每次都写审计，最大 20 MB。
//   - 一律按附件返回，由页面自己解析（同“文件”页的预览），浏览器不会把它当网页打开。

// maxReplyFiles 是一条回复最多列出多少个文件。
const maxReplyFiles = 12

// 认得的扩展名。fileHints 是它们的开头，给 mayHaveFile 粗看用：两处要一起改，漏了就会认不出文件。
const fileExts = `(?:png|jpe?g|gif|webp|pdf|docx?|xlsx?|pptx?|csv|tsv|md|zip)`

var fileHints = []string{"png", "jpg", "jpeg", "gif", "webp", "pdf", "doc", "xls", "ppt", "csv", "tsv", "md", "zip"}

var (
	// 反引号里的整条路径：文件名里可以有空格。
	quotedPathRe = regexp.MustCompile("(?i)`(/[^`\\n]+\\." + fileExts + ")`")
	// 没有引号的：遇到空白、引号、括号和中文标点就断开。
	barePathRe = regexp.MustCompile("(?i)[^\\s\"'`<>|*?()\\[\\]{},;，。；：、！？（）【】《》“”‘’「」]+\\." + fileExts)
	// 相对路径只认这些（多半是刚生成的）；.md、.csv 常常只是提到项目里的某个文件，要写绝对路径才算。
	madeFileRe = regexp.MustCompile(`(?i)\.(?:png|jpe?g|gif|webp|pdf|docx?|xlsx?|pptx?)$`)
)

// mayHaveFile 粗看一段文字里有没有“.png”“.pdf”这类字样。绝大多数回复里没有，不用再跑正则（几百个会话一起找时，时间几乎都花在正则上）。
// 会话存成 JSON 以后也能直接看：点号和英文字母不会被转义。
func mayHaveFile(text string) bool {
	for {
		i := strings.IndexByte(text, '.')
		if i < 0 {
			return false
		}
		text = text[i+1:]
		for _, x := range fileHints {
			if len(text) >= len(x) && strings.EqualFold(text[:len(x)], x) {
				return true
			}
		}
	}
}

// replyFiles 从一条回复里找出图片和文档的路径，按出现的顺序，不重复。relative 表示相对路径也算（助手在工作目录里运行）。
func replyFiles(text string, relative bool) []string {
	if !mayHaveFile(text) {
		return nil
	}
	var out []string
	add := func(p string) {
		switch {
		case strings.HasPrefix(p, "/"):
		case !relative || strings.HasPrefix(p, "~") || strings.Contains(p, "..") || !madeFileRe.MatchString(p):
			return
		}
		if base := path.Base(p); strings.HasPrefix(base, ".") || len(p) > 1024 || len(out) >= maxReplyFiles || slices.Contains(out, p) {
			return
		}
		out = append(out, p)
	}
	last := 0
	bare := func(s string) {
		for _, m := range barePathRe.FindAllStringIndex(s, -1) {
			// 后面还连着字的不是这个扩展名：a.md5、site.png.bak。
			if rest := s[m[1]:]; rest != "" && (isWord(rest[0]) || rest[0] == '/' || rest[0] == '.' && len(rest) > 1 && isWord(rest[1])) {
				continue
			}
			p := strings.TrimPrefix(s[m[0]:m[1]], "file://")
			if strings.Contains(p, "://") {
				continue // 网址
			}
			add(p[strings.LastIndexByte(p, ':')+1:]) // “MEDIA:/a.png”“截图:/a.png”
		}
	}
	for _, m := range quotedPathRe.FindAllStringSubmatchIndex(text, -1) {
		bare(text[last:m[0]])
		add(text[m[2]:m[3]])
		last = m[1]
	}
	bare(text[last:])
	return out
}

func isWord(c byte) bool {
	return c == '_' || c == '-' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// peerOf 找出写这条回复的助手。
func (c *agentChat) peerOf(host, kind, profile string) (chatPeer, bool) {
	for _, p := range c.Peers {
		if p.Host == host && p.Kind == kind && p.Profile == profile {
			return p, true
		}
	}
	return chatPeer{}, false
}

// withFiles 返回给页面看的一份：每条回复带上它提到的文件。存着的会话里没有这些，规则改了旧会话也跟着用新的。
func (c *agentChat) withFiles() *agentChat {
	v := *c
	v.Turns = slices.Clone(c.Turns)
	for i := range v.Turns {
		v.Turns[i].Replies = slices.Clone(v.Turns[i].Replies)
		if v.Turns[i].Proactive { // 主动消息是纯文字，不据此读取容器文件。
			continue
		}
		for j := range v.Turns[i].Replies {
			r := &v.Turns[i].Replies[j]
			if p, ok := v.peerOf(r.Host, r.Kind, r.Profile); ok && r.State == "ok" {
				r.Files = replyFiles(r.Text, p.Container == "" && p.Dir != "")
			}
		}
	}
	return &v
}

// agentChatFile 取会话里某条回复提到的一个文件。
func (s *Server) agentChatFile(w http.ResponseWriter, r *http.Request) {
	q, a := r.URL.Query(), chatActor(r)
	s.chatMu.Lock()
	c, err := s.chatLoad(a.ID, r.PathValue("id"))
	s.chatMu.Unlock()
	if err != nil {
		chatFail(w, err)
		return
	}
	turn, err := strconv.Atoi(q.Get("turn"))
	peer, ok := c.peerOf(q.Get("host"), q.Get("kind"), q.Get("profile"))
	if err != nil || turn < 0 || turn >= len(c.Turns) || !ok {
		writeErr(w, 404, "文件不存在")
		return
	}
	p, found := q.Get("path"), false
	for _, x := range c.withFiles().Turns[turn].Replies {
		found = found || peerKey(x.Host, x.Kind, x.Profile) == peer.key() && slices.Contains(x.Files, p)
	}
	if !found {
		writeErr(w, 404, "文件不存在")
		return
	}
	full := p
	if !path.IsAbs(p) {
		full = path.Join(peer.Dir, p)
	}
	full, ok = cleanRemote(full)
	if !ok {
		writeErr(w, 400, "路径必须是绝对路径")
		return
	}
	var data []byte
	if peer.Container != "" {
		data, err = s.Kernel.PreviewContainerFile(r.Context(), a, peer.Host, peer.Container, full)
	} else {
		data, err = s.Kernel.PreviewFile(r.Context(), a, peer.Host, full)
	}
	switch {
	case errors.Is(err, executor.ErrNotExist):
		writeErr(w, 404, "文件不存在")
	case errors.Is(err, kernel.ErrTooLarge):
		writeErr(w, 413, "文件超过 20 MB，页面上打不开，请到主机上取")
	case err != nil:
		fail(w, err)
	default:
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(path.Base(full)))
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		w.Write(data)
	}
}
