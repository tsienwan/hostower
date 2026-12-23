package gateway

import (
	"errors"
	"net/http"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/tsienwan/hostower/internal/executor"
)

func cleanRemote(p string) (string, bool) {
	if !strings.HasPrefix(p, "/") || strings.ContainsRune(p, 0) {
		return "", false
	}
	return path.Clean(p), true
}

func (s *Server) listDir(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	p, ok := cleanRemote(q.Get("path"))
	if !ok {
		writeErr(w, 400, "路径必须是绝对路径")
		return
	}
	entries, err := s.Kernel.ListDir(r.Context(), actor(sessionOf(r)), q.Get("host"), p)
	if err != nil {
		if errors.Is(err, executor.ErrNotExist) {
			writeErr(w, 404, "目录不存在")
			return
		}
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"path": p, "entries": entries})
}

func (s *Server) readFile(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	p, ok := cleanRemote(q.Get("path"))
	if !ok {
		writeErr(w, 400, "路径必须是绝对路径")
		return
	}
	data, err := s.Kernel.ReadFile(r.Context(), actor(sessionOf(r)), q.Get("host"), p)
	if err != nil {
		if errors.Is(err, executor.ErrNotExist) {
			writeErr(w, 404, "文件不存在")
			return
		}
		fail(w, err)
		return
	}
	out := map[string]any{"path": p, "size": len(data), "truncated": len(data) >= 1<<20}
	if utf8.Valid(data) {
		out["content"] = string(data)
	} else {
		out["binary"] = true
	}
	writeSecret(w, 200, out) // 配置文件里常有密码
}

func (s *Server) writeFile(w http.ResponseWriter, r *http.Request) {
	var in struct{ Host, Path, Content, Intent string }
	if !readJSON(w, r, &in) {
		return
	}
	p, ok := cleanRemote(in.Path)
	if !ok {
		writeErr(w, 400, "路径必须是绝对路径")
		return
	}
	req, err := s.Kernel.SubmitFileWrite(r.Context(), actor(sessionOf(r)), in.Host, p, []byte(in.Content), strings.TrimSpace(in.Intent))
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, req)
}
