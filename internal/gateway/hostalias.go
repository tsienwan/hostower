package gateway

import (
	"errors"
	"net/http"

	"github.com/tsienwan/hostower/internal/hostalias"
	"github.com/tsienwan/hostower/internal/kernel/audit"
)

var errAliasAudit = errors.New("写审计失败，没有修改")

// saveHostAlias 设置或去掉主机的别名：对外显示的名字，不碰主机，也不改真名。先写审计，写不进去就不改。
func (s *Server) saveHostAlias(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !ownerOnly(w, r) || !s.knownHost(w, name) {
		return
	}
	var in struct {
		Alias string `json:"alias"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	alias, err := s.Aliases.Set(r.Context(), name, in.Alias, func(old, now string) error {
		msg := "别名改成“" + now + "”"
		if now == "" {
			msg = "去掉别名“" + old + "”"
		}
		if err := s.auditErr(r, audit.Entry{Type: "host.alias.updated", Host: name, Message: msg, Detail: map[string]any{"from": old, "to": now}}); err != nil {
			return errAliasAudit
		}
		return nil
	})
	switch {
	case errors.Is(err, errAliasAudit), errors.Is(err, hostalias.ErrStore):
		writeErr(w, 500, err.Error())
	case err != nil:
		writeErr(w, 400, err.Error())
	default:
		writeJSON(w, 200, map[string]any{"alias": alias})
	}
}
