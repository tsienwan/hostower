package gateway

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/tsienwan/hostower/internal/inventory"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/risk"
	"github.com/tsienwan/hostower/internal/snippet"
)

type targetPreview struct {
	Host     string         `json:"host"`
	Command  string         `json:"command"`
	Level    risk.Level     `json:"level"`
	Findings []risk.Finding `json:"findings"`
}

type submitBody struct {
	Command  string           `json:"command"`
	Snippet  string           `json:"snippet"`
	Params   map[string]any   `json:"params"`
	Selector string           `json:"selector"`
	Hosts    []string         `json:"hosts"`
	Intent   string           `json:"intent"`
	Strategy *kernel.Strategy `json:"strategy"`
	// Draft 是还没保存的 Snippet，只用于预览（提交时会被忽略）。
	Draft *snippet.Snippet `json:"draft"`
}

// plan 把请求体变成“每台主机上的实际命令”。预览和提交共用这一段，
// 所以批准人预览到的和内核收到的是同一份渲染结果。
func (s *Server) plan(in submitBody) (kernel.CommandSpec, []targetPreview, error) {
	var spec kernel.CommandSpec
	hs, err := s.resolve(in.Selector, in.Hosts)
	if err != nil {
		return spec, nil, err
	}
	spec.Intent = strings.TrimSpace(in.Intent)
	spec.Commands = map[string]string{}
	if in.Strategy != nil {
		spec.Strategy = *in.Strategy
	}
	var render func(inventory.Host) (string, error)
	if in.Snippet != "" || in.Draft != nil {
		sn, ok := s.Snippets()[in.Snippet]
		if in.Draft != nil {
			draft, _, err := snippet.FromSpec(*in.Draft)
			if err != nil {
				return spec, nil, err
			}
			sn, ok = draft, true
		}
		if !ok {
			return spec, nil, errors.New("Snippet " + in.Snippet + " 不存在")
		}
		params, err := sn.Validate(in.Params)
		if err != nil {
			return spec, nil, err
		}
		spec.Snippet = sn.Name + "@" + sn.Version
		spec.Declared = sn.Level
		if in.Strategy == nil {
			spec.Strategy = kernel.Strategy{Concurrency: sn.Strategy.Concurrency, Canary: sn.Strategy.Canary, StopOnError: sn.Strategy.StopOnError}
		}
		if spec.Intent == "" {
			spec.Intent = sn.Title
		}
		render = func(h inventory.Host) (string, error) { return sn.Render(params, h) }
	} else {
		cmd := strings.TrimSpace(in.Command)
		if cmd == "" {
			return spec, nil, errors.New("命令为空")
		}
		if len(cmd) > 16<<10 {
			return spec, nil, errors.New("命令过长")
		}
		render = func(inventory.Host) (string, error) { return cmd, nil }
	}
	previews := make([]targetPreview, 0, len(hs))
	for _, h := range hs {
		cmd, err := render(h)
		if err != nil {
			return spec, nil, err
		}
		spec.Hosts = append(spec.Hosts, h.Name)
		spec.Commands[h.Name] = cmd
		lvl, fs := s.Kernel.Assess(h, cmd, spec.Declared)
		previews = append(previews, targetPreview{Host: h.Name, Command: cmd, Level: lvl, Findings: fs})
	}
	return spec, previews, nil
}

func (s *Server) preview(w http.ResponseWriter, in submitBody) {
	_, previews, err := s.plan(in)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	lvl := risk.L0
	for _, p := range previews {
		lvl = risk.Max(lvl, p.Level)
	}
	writeJSON(w, 200, map[string]any{"level": lvl, "targets": previews})
}

func (s *Server) classify(w http.ResponseWriter, r *http.Request) {
	var in submitBody
	if !readJSON(w, r, &in) {
		return
	}
	s.preview(w, in)
}

func (s *Server) renderSnippet(w http.ResponseWriter, r *http.Request) {
	var in submitBody
	if !readJSON(w, r, &in) {
		return
	}
	in.Snippet = r.PathValue("name")
	s.preview(w, in)
}

func (s *Server) submit(w http.ResponseWriter, r *http.Request) {
	var in submitBody
	if !readJSON(w, r, &in) {
		return
	}
	in.Draft = nil // 只有保存过的 Snippet 才能执行
	spec, _, err := s.plan(in)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	req, err := s.Kernel.SubmitCommand(r.Context(), actor(sessionOf(r)), spec)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, req)
}

func (s *Server) listRequests(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 {
		limit = 100
	}
	writeJSON(w, 200, map[string]any{"requests": s.Kernel.List(limit)})
}

func (s *Server) getRequest(w http.ResponseWriter, r *http.Request) {
	req, err := s.Kernel.Get(r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, req)
}

func (s *Server) approve(w http.ResponseWriter, r *http.Request) {
	var in struct{ Digest, Typed string }
	if !readJSON(w, r, &in) {
		return
	}
	sess := sessionOf(r)
	id := r.PathValue("id")
	proof := kernel.Proof{Digest: in.Digest, Typed: strings.TrimSpace(in.Typed)}
	// 只有 L2、L3 才消耗二次验证；验证是一次性的。
	if cur, err := s.Kernel.Get(id); err == nil && cur.Level >= risk.L2 && cur.State == kernel.StatePending {
		proof.Reauthed = s.Auth.ConsumeReauth(sess)
		proof.DevBypass = proof.Reauthed && sess.Dev
	}
	req, err := s.Kernel.Approve(r.Context(), id, actor(sess), proof)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, req)
}

func (s *Server) deny(w http.ResponseWriter, r *http.Request) {
	var in struct{ Reason string }
	if !readJSON(w, r, &in) {
		return
	}
	req, err := s.Kernel.Deny(r.Context(), r.PathValue("id"), actor(sessionOf(r)), strings.TrimSpace(in.Reason))
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, req)
}

func (s *Server) cancel(w http.ResponseWriter, r *http.Request) {
	req, err := s.Kernel.Cancel(r.Context(), r.PathValue("id"), actor(sessionOf(r)))
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, req)
}
