package gateway

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/tsienwan/hostower/internal/kernel/audit"
)

var auditTypeRe = regexp.MustCompile(`^[a-z][a-z.]{1,48}$`)

func (s *Server) auditList(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	size, _ := strconv.Atoi(q.Get("size"))
	if size <= 0 || size > 200 {
		size = 20
	}
	if page < 0 {
		page = 0
	}
	var types []string
	for _, t := range strings.Split(q.Get("types"), ",") {
		if auditTypeRe.MatchString(t) && len(types) < 40 {
			types = append(types, t)
		}
	}
	recs, total, err := s.Kernel.Audit().Page(r.Context(), audit.Filter{Text: q.Get("q"), Types: types, All: q.Get("scope") == "all", QuietTools: quietTools, Limit: size, Offset: page * size})
	if err != nil {
		writeErr(w, 500, "读取审计失败")
		return
	}
	writeJSON(w, 200, map[string]any{"records": recs, "total": total})
}

func (s *Server) auditVerify(w http.ResponseWriter, r *http.Request) {
	res, err := s.Kernel.VerifyAudit(r.Context())
	if err != nil {
		writeErr(w, 500, "校验失败："+err.Error())
		return
	}
	writeJSON(w, 200, res)
}
