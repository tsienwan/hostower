package gateway

import (
	"encoding/json"
	"net/http"
	"regexp"
	"time"

	"github.com/coder/websocket"
)

// stream 是一条多路复用的 WebSocket：请求状态、流式输出、主机状态、系统事件。
// 握手时校验 Origin（由 websocket.Accept 完成：来源必须与 Host 一致）。
// streamBeat 是实时通道发心跳的间隔。页面超过它的三倍没收到任何消息就认为连接断了。
var streamBeat = 15 * time.Second

func (s *Server) stream(w http.ResponseWriter, r *http.Request) {
	sess := sessionOf(r)
	c, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer c.CloseNow()
	ctx := c.CloseRead(r.Context())
	events, unsubscribe := s.Kernel.Subscribe()
	defer unsubscribe()
	check := time.NewTicker(30 * time.Second)
	defer check.Stop()
	// 心跳：浏览器看不到协议层的 ping，网络悄悄断掉时它那头的连接会一直显示“已连接”。
	// 定时发一条页面看得见的消息，页面隔久了收不到就自己重连（见 web/src/store.ts 的 streamSilence）。
	beat := time.NewTicker(streamBeat)
	defer beat.Stop()
	token := ""
	if ck, err := r.Cookie(cookieName); err == nil {
		token = ck.Value
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-check.C:
			// 会话被吊销或过期后，实时通道也要断开。
			cur, err := s.Auth.Lookup(token)
			if err != nil || cur.User.ID != sess.User.ID {
				c.Close(websocket.StatusPolicyViolation, "会话已失效")
				return
			}
			s.Auth.Touch(cur, s.client(r)) // 页面开着就算在用
			if err := c.Ping(ctx); err != nil {
				return
			}
		case <-beat.C:
			wctx, cancel := contextWithTimeout(ctx, 10*time.Second)
			err := c.Write(wctx, websocket.MessageText, []byte(`{"type":"ping"}`))
			cancel()
			if err != nil {
				return
			}
		case ev := <-events:
			data, err := json.Marshal(ev)
			if err != nil {
				continue
			}
			wctx, cancel := contextWithTimeout(ctx, 10*time.Second)
			err = c.Write(wctx, websocket.MessageText, data)
			cancel()
			if err != nil {
				return
			}
		}
	}
}

var sourceRepoRe = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)

// sourceURL 是源代码的地址：发布构建编译进了仓库名（owner/name）就指向它，否则为空（自己编译的由编译的人负责告知）。
func (s *Server) sourceURL() string {
	if !sourceRepoRe.MatchString(s.SourceRepo) {
		return ""
	}
	return "https://github.com/" + s.SourceRepo
}
