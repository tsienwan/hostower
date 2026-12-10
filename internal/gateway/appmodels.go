package gateway

import "net/http"

// appModelList 返回一种 AI 工具各个供应商现在的模型候选（来自公开的模型目录，见 apps/models.go）。
// 只读：目录查不到时返回空的候选和原因，页面照常用内置的预置；模型名始终可以手输。
func (s *Server) appModelList(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.appModels.For(r.Context(), r.URL.Query().Get("kind")))
}
