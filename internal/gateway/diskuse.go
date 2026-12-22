package gateway

import (
	"context"
	"errors"
	"net/http"

	"github.com/tsienwan/hostower/internal/diskuse"
	"github.com/tsienwan/hostower/internal/kernel"
)

// 主机页的“磁盘”：看占用是只读查询；清理只生成请求，命令按检查结果拼出来，只认列出来的那几项。

var errSecretDir = errors.New("这个目录放着密钥或凭据，不在这里查看")

func (s *Server) diskQuery(w http.ResponseWriter, r *http.Request, command func(dir string) string) (dir, out string, ok bool) {
	dir, err := diskuse.CleanPath(r.URL.Query().Get("path"))
	if err != nil {
		writeErr(w, 400, err.Error())
		return "", "", false
	}
	out, _, err = s.Kernel.Query(r.Context(), actor(sessionOf(r)), r.PathValue("name"), command(dir))
	if errors.Is(err, kernel.ErrNotAllowed) {
		err = errSecretDir
	}
	if err != nil {
		fail(w, err)
		return "", "", false
	}
	return dir, out, true
}

func (s *Server) hostDisk(w http.ResponseWriter, r *http.Request) {
	if dir, out, ok := s.diskQuery(w, r, diskuse.UsageCommand); ok {
		writeJSON(w, 200, diskuse.ParseUsage(dir, out))
	}
}

func (s *Server) hostDiskFiles(w http.ResponseWriter, r *http.Request) {
	if _, out, ok := s.diskQuery(w, r, diskuse.FilesCommand); ok {
		writeJSON(w, 200, diskuse.ParseFiles(out))
	}
}

func (s *Server) diskClean(ctx context.Context, a kernel.Actor, host string) (diskuse.Clean, error) {
	out, _, err := s.Kernel.Query(ctx, a, host, diskuse.CleanCommand)
	if err != nil {
		return diskuse.Clean{}, err
	}
	return diskuse.ParseClean(out), nil
}

func (s *Server) hostDiskClean(w http.ResponseWriter, r *http.Request) {
	c, err := s.diskClean(r.Context(), actor(sessionOf(r)), r.PathValue("name"))
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, c)
}

// hostDiskCleanRun 重新检查一遍，把选中的几项拼成一条清理命令，生成请求。
func (s *Server) hostDiskCleanRun(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Items []string `json:"items"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	req, err := s.doDiskClean(r.Context(), actor(sessionOf(r)), r.PathValue("name"), in.Items)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, req)
}

func (s *Server) doDiskClean(ctx context.Context, a kernel.Actor, host string, items []string) (*kernel.Request, error) {
	c, err := s.diskClean(ctx, a, host)
	if err != nil {
		return nil, err
	}
	cmd, intent, err := diskuse.ActionCommand(c, items)
	if err != nil {
		return nil, err
	}
	return s.Kernel.SubmitCommand(ctx, a, kernel.CommandSpec{Hosts: []string{host}, Commands: map[string]string{host: cmd}, Intent: intent})
}
