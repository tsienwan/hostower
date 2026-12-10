package gateway

import (
	"net/http"
	"sort"

	"github.com/tsienwan/hostower/internal/kernel/audit"
	"github.com/tsienwan/hostower/internal/snippet"
)

func (s *Server) snippets(w http.ResponseWriter, r *http.Request) {
	all := s.Snippets()
	names := make([]string, 0, len(all))
	for n := range all {
		names = append(names, n)
	}
	sort.Strings(names)
	out := make([]any, 0, len(names))
	for _, n := range names {
		out = append(out, all[n])
	}
	writeJSON(w, 200, map[string]any{"snippets": out})
}

func (s *Server) saveSnippet(w http.ResponseWriter, r *http.Request, create bool) {
	if !ownerOnly(w, r) {
		return
	}
	var in snippet.Snippet
	if !readJSON(w, r, &in) {
		return
	}
	if !create {
		in.Name = r.PathValue("name")
	}
	sn, err := s.SaveSnippet(in, create)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	typ := "snippet.updated"
	if create {
		typ = "snippet.created"
	}
	s.audit(r, audit.Entry{Type: typ, Snippet: sn.Name + "@" + sn.Version, Command: sn.Command, Level: sn.Level.String(), Message: sn.Title})
	writeJSON(w, 200, sn)
}

func (s *Server) createSnippet(w http.ResponseWriter, r *http.Request) { s.saveSnippet(w, r, true) }
func (s *Server) updateSnippet(w http.ResponseWriter, r *http.Request) { s.saveSnippet(w, r, false) }

func (s *Server) deleteSnippet(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) {
		return
	}
	name := r.PathValue("name")
	if err := s.DeleteSnippet(name); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	s.audit(r, audit.Entry{Type: "snippet.deleted", Snippet: name})
	writeJSON(w, 200, map[string]any{"ok": true})
}
