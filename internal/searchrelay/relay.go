// Package searchrelay 为独立只读搜索适配器区分助手授权。它和适配器共享网络命名空间，
// 不连接面板、不打开面板数据库，也不需要索引站点密钥。
package searchrelay

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"
)

const (
	path           = "/agent-resources"
	upstream       = "http://127.0.0.1:8661" + path
	local          = "http://127.0.0.1:8660" + path
	maxRequest     = 16 << 10
	maxResponse    = 64 << 10
	maxActive      = 16
	grantsPath     = "/run/search-access/grants"
	maxGrantsBytes = 32 * (31 + 1 + 64 + 1) // 名称、冒号、摘要和分隔符（末尾可带换行）
	probe          = `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`
)

var (
	tokenPattern = regexp.MustCompile(`^aleph_res_[A-Za-z0-9_-]{43}$`)
	grantPattern = regexp.MustCompile(`^([a-z0-9][a-z0-9-]{0,30}):([0-9a-f]{64})$`)
	errConfig    = errors.New("只读搜索中继配置无效，请核对适配器密钥及各助手的授权摘要")
)

type grant struct {
	digest [sha256.Size]byte
	id     string
}

type relay struct {
	token, healthKey string
	grants           []grant
	grantsFile       string
	busy             chan struct{}
	client           *http.Client
}

// Run 只接受健康检查开关。地址、协议及端口不能由请求或环境变量指定。
func Run(args []string) error {
	if len(args) > 1 || len(args) == 1 && args[0] != "-check" && args[0] != "--check" {
		return errors.New("用法：hostower search-relay [-check]")
	}
	s, err := fromEnvironment()
	if err != nil {
		return err
	}
	if len(args) == 1 {
		return s.check()
	}
	server := &http.Server{
		Addr: ":8660", Handler: s, ReadHeaderTimeout: 3 * time.Second,
		ReadTimeout: 5 * time.Second, WriteTimeout: 70 * time.Second,
		IdleTimeout: 15 * time.Second, MaxHeaderBytes: 8 << 10,
		ErrorLog: log.New(io.Discard, "", 0),
	}
	return server.ListenAndServe()
}

func fromEnvironment() (*relay, error) {
	file, fromFile := os.LookupEnv("SEARCH_GRANTS_FILE")
	raw, fromEnv := os.LookupEnv("SEARCH_GRANTS")
	if fromFile && (file != grantsPath || fromEnv) {
		return nil, errConfig
	}
	s, err := newRelay(os.Getenv("ALEPH_SEARCH_TOKEN"), raw)
	if err != nil {
		return nil, err
	}
	s.grantsFile = file
	return s, nil
}

func newRelay(token, raw string) (*relay, error) {
	if !tokenPattern.MatchString(token) {
		return nil, errConfig
	}
	grants, err := parseGrants(token, raw)
	if err != nil {
		return nil, err
	}
	s := &relay{
		token: token, grants: grants, busy: make(chan struct{}, maxActive),
		client: &http.Client{
			// Aleph 会给索引请求留出 55 秒，避免中继提前中断慢站点的搜索。
			Timeout:       62 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
			Transport: &http.Transport{
				DialContext:        (&net.Dialer{Timeout: 2 * time.Second}).DialContext,
				DisableCompression: true, IdleConnTimeout: 20 * time.Second,
				// 慢搜索占满普通名额后，仍允许两次探针同时核对工具。
				MaxResponseHeaderBytes: 8 << 10, MaxConnsPerHost: maxActive + 2,
			},
		},
	}
	// 探针凭据与助手授权分开，不能拿来查资源。
	check := sha256.Sum256([]byte("hostower/search-relay/check/" + token))
	s.healthKey = "check_" + hex.EncodeToString(check[:])
	return s, nil
}

// 按请求打开当前文件。主机原子替换后不用重启，也不能在读取失败时回退到旧授权。
func (s *relay) currentGrants() ([]grant, error) {
	if s.grantsFile == "" {
		return s.grants, nil
	}
	info, err := os.Lstat(s.grantsFile)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxGrantsBytes {
		return nil, errConfig
	}
	f, err := os.Open(s.grantsFile)
	if err != nil {
		return nil, errConfig
	}
	defer f.Close()
	if opened, err := f.Stat(); err != nil || !os.SameFile(info, opened) {
		return nil, errConfig
	}
	data, err := io.ReadAll(io.LimitReader(f, maxGrantsBytes+1))
	if err != nil || len(data) > maxGrantsBytes {
		return nil, errConfig
	}
	return parseGrants(s.token, strings.TrimSuffix(string(data), "\n"))
}

func parseGrants(token, raw string) ([]grant, error) {
	if raw == "" {
		return nil, nil
	}
	if len(raw) >= maxGrantsBytes {
		return nil, errConfig
	}
	var grants []grant
	names, ids, refs := map[string]bool{}, map[string]bool{}, map[string]bool{}
	internal := sha256.Sum256([]byte(token))
	for _, entry := range strings.Split(raw, ",") {
		m := grantPattern.FindStringSubmatch(entry)
		if m == nil || names[m[1]] || len(grants) >= 32 {
			return nil, errConfig
		}
		var g grant
		_, _ = hex.Decode(g.digest[:], []byte(m[2]))
		// Hostower 按 16 位十六进制编号区分各授权，不暴露原始摘要或共享编号。
		sum := sha256.Sum256([]byte("hostower/search-relay/grant/" + m[2]))
		g.id = hex.EncodeToString(sum[:8])
		// 面板用摘要前 16 位定位应用密钥，和授权编号都不能冲突。
		ref := m[2][:16]
		if g.digest == internal || ids[g.id] || refs[ref] {
			return nil, errConfig
		}
		names[m[1]], ids[g.id], refs[ref] = true, true, true
		grants = append(grants, g)
	}
	return grants, nil
}

func (s *relay) authorize(r *http.Request) (id string, health bool) {
	auth := r.Header.Values("Authorization")
	if len(auth) != 1 {
		return "", false
	}
	key, ok := strings.CutPrefix(auth[0], "Bearer ")
	if !ok {
		return "", false
	}
	grants, err := s.currentGrants()
	if err != nil {
		return "", false
	}
	if subtle.ConstantTimeCompare([]byte(key), []byte(s.healthKey)) == 1 {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		return "", err == nil && host == "127.0.0.1"
	}
	if !tokenPattern.MatchString(key) {
		return "", false
	}
	digest := sha256.Sum256([]byte(key))
	for _, g := range grants {
		if subtle.ConstantTimeCompare(digest[:], g.digest[:]) == 1 {
			id = g.id
		}
	}
	return id, false
}

func (s *relay) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.RequestURI != path {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if r.Method != "POST" {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	id, health := s.authorize(r)
	if id == "" && !health {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	typ, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || typ != "application/json" || len(r.Header.Values("Content-Type")) != 1 ||
		len(r.Header.Values("Content-Encoding")) != 0 || len(r.Header.Values("Origin")) != 0 || len(r.Trailer) != 0 {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if !health {
		select {
		case s.busy <- struct{}{}:
			defer func() { <-s.busy }()
		default:
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequest))
	if err != nil {
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		return
	}
	call, ok := parseRequest(body)
	if !ok || health && string(body) != probe {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	// 只有搜索需要等索引站。握手要早于接入端的 12 秒超时结束，探针还要能重试。
	ctx := r.Context()
	if call.method != "tools/call" {
		budget := 8 * time.Second
		if health {
			budget = time.Second
		}
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, budget)
		defer cancel()
	}
	data, ok := s.forward(ctx, call, id)
	if !ok {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			w.WriteHeader(http.StatusGatewayTimeout)
			return
		}
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	if health {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if call.method == "notifications/initialized" {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(data)
}

// 每次都新建请求，只发送本进程自己的凭据，禁止继承调用者的转发头、Cookie、会话和地址。
func (s *relay) post(ctx context.Context, addr, token string, body []byte) (int, []byte) {
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, addr, bytes.NewReader(body))
	if err != nil {
		return 0, nil
	}
	r.Header.Set("Authorization", "Bearer "+token)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json")
	res, err := s.client.Do(r)
	if err != nil {
		return 0, nil
	}
	defer res.Body.Close()
	if res.ContentLength > maxResponse {
		return 0, nil
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxResponse+1))
	if err != nil || len(data) > maxResponse {
		return 0, nil
	}
	return res.StatusCode, data
}

func (s *relay) forward(ctx context.Context, call request, id string) ([]byte, bool) {
	req := object{"jsonrpc": "2.0", "method": call.method, "params": call.params}
	notify := call.method == "notifications/initialized"
	if !notify {
		req["id"] = 1
	}
	data, err := json.Marshal(req)
	if err != nil {
		return nil, false
	}
	status, data := s.post(ctx, upstream, s.token, data)
	if notify {
		return nil, status == http.StatusAccepted && len(data) == 0
	}
	if status != http.StatusOK {
		return nil, false
	}
	result, ok := parseResult(data, call.method, id)
	if !ok {
		return nil, false
	}
	out, err := json.Marshal(object{"jsonrpc": "2.0", "id": call.id, "result": result})
	return out, err == nil && len(out) <= maxResponse && !bytes.Contains(out, []byte("aleph_res_"))
}

// 只接受中继回环探针成功的无内容响应。适配器可能比中继稍晚开始监听。
func (s *relay) check() error {
	ctx, cancel := context.WithTimeout(context.Background(), 2400*time.Millisecond)
	defer cancel()
	for {
		status, _ := s.post(ctx, local, s.healthKey, []byte(probe))
		if status == http.StatusNoContent {
			return nil
		}
		select {
		case <-ctx.Done():
			return errors.New("只读搜索中继或适配器未就绪")
		case <-time.After(150 * time.Millisecond):
		}
	}
}
