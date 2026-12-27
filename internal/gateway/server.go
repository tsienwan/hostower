// Package gateway 是唯一的网络入口：认证、来源校验、限速，然后把操作交给内核。
// 网关自己不碰主机，也没有绕过内核的接口。
package gateway

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/tsienwan/hostower/internal/app"
	"github.com/tsienwan/hostower/internal/apps"
	"github.com/tsienwan/hostower/internal/auditfwd"
	"github.com/tsienwan/hostower/internal/auth"
	"github.com/tsienwan/hostower/internal/executor"
	"github.com/tsienwan/hostower/internal/hostalias"
	"github.com/tsienwan/hostower/internal/inventory"
	"github.com/tsienwan/hostower/internal/kernel"
	"github.com/tsienwan/hostower/internal/kernel/audit"
	"github.com/tsienwan/hostower/internal/kernel/risk"
	"github.com/tsienwan/hostower/internal/metrics"
	"github.com/tsienwan/hostower/internal/netcfg"
	"github.com/tsienwan/hostower/internal/notify"
	"github.com/tsienwan/hostower/internal/oidc"
	"github.com/tsienwan/hostower/internal/secrets"
	"github.com/tsienwan/hostower/internal/selfmon"
	"github.com/tsienwan/hostower/internal/snippet"
	"github.com/tsienwan/hostower/internal/speedtest"
	"github.com/tsienwan/hostower/internal/update"
	"github.com/tsienwan/hostower/internal/webfiles"
)

// Options 是网关的依赖和配置。
type Options struct {
	Version string
	// Build 是正在运行的可执行文件的构建封签校验结果（“官方构建”标识）。
	Build update.BuildInfo
	// SourceRepo 是源代码仓库（owner/name）。AGPL 要求通过网络提供服务时告诉用户去哪里拿源代码。
	SourceRepo string
	// Restart 让 Hostower 优雅停下，再用磁盘上同一个位置的可执行文件原地重新启动（重新读取面板设置）。
	// 为 nil 表示这个平台不支持。
	Restart   func() error
	Dev       bool
	PublicURL string
	// AltOrigins 是备用地址（已经规整成 Origin 的写法）：从这些地址打开面板也算本站。
	// 链接、通知、回调地址仍然用 PublicURL。
	AltOrigins []string
	// TrustProxy 表示前面有一层终结 TLS 的反向代理，X-Forwarded-For 可信。
	TrustProxy bool
	Kernel     *kernel.Kernel
	Auth       *auth.Service
	Sampler    *metrics.Sampler
	Secrets    *secrets.Store
	// SSHCert 是 SSH 执行器里管短期证书的那一部分（读状态、改开关）；它不在主机上执行任何东西。
	SSHCert  executor.CertAdmin
	Snippets func() map[string]*snippet.Snippet
	Reload   func() error
	// 页面管理的主机。配置文件里的主机在这里是只读的。
	SaveHost   func(h inventory.Host, create bool) error
	DeleteHost func(name string) error
	Executors  func() []string
	// 页面管理的 Snippet。
	SaveSnippet   func(spec snippet.Snippet, create bool) (*snippet.Snippet, error)
	DeleteSnippet func(name string) error
	// 面板设置（监听地址、TLS、会话时长）。
	Panel     func() (app.PanelView, error)
	SavePanel func(map[string]string) (app.Config, error)
	Started   time.Time
	// Self 返回 Hostower 所在这台机器的监测数据。
	Self func() selfmon.Status
	// Update 是自我更新。
	Update *update.Updater
	// Notify 是通知中心。
	Notify *notify.Hub
	// Aliases 是主机的别名（见 internal/hostalias）。
	Aliases *hostalias.Book
	// AuditFwd 是审计外发（见 internal/auditfwd）。
	AuditFwd *auditfwd.Forwarder
	// Speedtest 存着解析好的测速结果。
	Speedtest *speedtest.Service
	// OIDC 是用身份提供方登录。
	OIDC *oidc.Service
	// AuditArchiveDir 是审计归档文件放在哪里（数据目录下的 audit-archive）。
	AuditArchiveDir string
	// DataDir 是数据目录：面板自动备份自己时从这里收、写到这里的 panel-backups。
	DataDir string
	// DB 只给聊天入口保存它的设置和绑定用。
	DB  *sql.DB
	Web fs.FS // 构建好的前端；可以为 nil
	Log *slog.Logger
}

// Server 是 HTTP 网关。
type Server struct {
	Options
	origin  string
	origins map[string]bool // 访问地址加上备用地址
	secure  bool
	limiter *limiter
	// stun 是泄露检测用的 STUN 服务，只在检测时临时打开（见 leak.go）。
	stun stunServer
	// dns 是 DNS 泄露检测用的权威 DNS，同样只在检测时临时打开（见 leakdns.go）。
	dns dnsServer
	// mcpLimiter 按 MCP 令牌限速。
	mcpLimiter *limiter
	// promLimiter 给 /metrics 限速。
	promLimiter *limiter
	// linkLimiter 按会话令牌限速。
	linkLimiter *limiter
	// linkBotLimiter 按会话令牌限制一小时能新建几个智能体。
	linkBotLimiter *limiter
	// linkEditLimiter 按会话令牌限制一小时能改几次智能体。
	linkEditLimiter *limiter
	link            linkCrew
	// 主动消息只保留短期、一次性的发送凭证，不把未发出的消息写进会话。
	proactive        sync.Map // 发送凭证 → *proactiveDraft
	proactiveLimit   *limiter
	proactiveBoxes   sync.Map // 令牌编号与助手摘要 → *chatPeer，仅供短期定位
	proactiveRunning sync.Map // 同一个助手一次只能有一轮判断
	bot              *chatBot
	// 应用市场：内置目录，以及查 npm 最新版本（检测命令行工具的更新）。
	apps        *apps.Catalog
	appRegistry *apps.Registry
	// appModels 查公开的模型目录（配置 AI 工具时的模型候选）。
	appModels *apps.ModelCatalog
	appAuto   *appAuto
	sites     siteWatch // 网站检查：要检查哪些站点、上次的结果
	agentAuto *appAuto  // 增强采集程序的自动更新：沿用应用自动更新的“发起过什么”记录
	checkups  checkups  // 安全体检的结果，只在内存里
	// panelBackup 是面板自动备份自己的设置和状态（见 panelbackup.go）。
	panelBackup *panelBackup
	// chatMu 让会话的读、改、写一次只有一个（见 agentchat.go）。
	chatMu sync.Mutex
	// crewMu 让换主 Agent、改智能体一次只有一个（见 crewmain.go）。和 chatMu 不会同时拿着。
	crewMu sync.Mutex
	// memoryMu 让改“记忆”和清理旧密钥一次只有一个（见 appmemory.go）。
	memoryMu sync.Mutex
	// 仅占用正在提交资源接入或改配操作的主机和实例。提交后由内核请求状态接管。
	resourceChanges sync.Map // appTarget → struct{}
	// capsMu 管各个助手能用的模型的记录（见 agentcaps.go）。
	capsMu sync.Mutex
}

const cookieName = "hostower_session"

// New 创建网关。
func New(o Options) (*Server, error) {
	u, err := url.Parse(o.PublicURL)
	if err != nil {
		return nil, err
	}
	s := &Server{Options: o, origin: auth.Origin(u), secure: u.Scheme == "https", limiter: newLimiter(20, time.Minute), mcpLimiter: newLimiter(mcpPerMinute, time.Minute), promLimiter: newLimiter(promPerMinute, time.Minute), linkLimiter: newLimiter(linkPerMinute, time.Minute), linkBotLimiter: newLimiter(linkBotsPerHour, time.Hour), linkEditLimiter: newLimiter(linkEditsPerHour, time.Hour)}
	s.proactiveLimit = newLimiter(60, time.Hour)
	s.origins = map[string]bool{s.origin: true}
	for _, a := range o.AltOrigins {
		s.origins[a] = true
	}
	s.bot = newChatBot(s)
	if s.apps, err = apps.Builtin(); err != nil {
		return nil, fmt.Errorf("内置应用目录：%w", err)
	}
	s.appRegistry = apps.NewRegistry()
	s.appModels = apps.NewModelCatalog()
	s.loadAppAuto()
	s.loadPanelBackup()
	s.loadAgentAuto()
	return s, nil
}

type ctxKey struct{}

func sessionOf(r *http.Request) *auth.Session {
	s, _ := r.Context().Value(ctxKey{}).(*auth.Session)
	return s
}

// actor 把已认证的会话变成内核认识的发起人。等级上限来自角色，调用方无法自报。
func actor(s *auth.Session) kernel.Actor {
	a := kernel.Actor{ID: s.User.ID, Name: s.User.Name, Kind: kernel.Human, Entry: "web"}
	switch s.User.Role {
	case "owner":
		a.MaxLevel, a.CanApprove = risk.L3, true // 只有所有者能批准 L3（还要在网页上当场验证）
	case "ops":
		a.MaxLevel, a.CanApprove = risk.L2, true
	case "operator":
		a.MaxLevel = risk.L0
	default:
		a.MaxLevel = risk.L0
	}
	return a
}

// Handler 返回完整的 HTTP 处理器。
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	pub := func(pattern string, h http.HandlerFunc) { mux.Handle(pattern, s.api(h, false)) }
	priv := func(pattern string, h http.HandlerFunc) { mux.Handle(pattern, s.api(h, true)) }

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok\n")) })

	pub("GET /api/v1/bootstrap", s.bootstrap)
	pub("POST /api/v1/auth/login/begin", s.limited(s.loginBegin))
	pub("POST /api/v1/auth/login/finish", s.limited(s.loginFinish))
	pub("POST /api/v1/auth/dev", s.limited(s.devLogin))
	pub("POST /api/v1/auth/password/login", s.limited(s.passwordLogin))
	pub("POST /api/v1/auth/password/totp", s.limited(s.passwordTOTP))
	pub("GET /api/v1/auth/oidc/start", s.limited(s.oidcStart))
	pub("GET /api/v1/auth/oidc/callback", s.limited(s.oidcCallback))
	priv("GET /api/v1/auth/oidc", s.oidcSettings)
	priv("PUT /api/v1/auth/oidc", s.oidcSettings)
	priv("POST /api/v1/auth/logout", s.logout)
	priv("GET /api/v1/auth/sessions", s.authSessions)
	priv("DELETE /api/v1/auth/sessions/{id}", s.endSession)
	priv("POST /api/v1/auth/reauth/begin", s.reauthBegin)
	priv("POST /api/v1/auth/reauth/finish", s.reauthFinish)
	priv("GET /api/v1/auth/passkeys", s.passkeys)
	priv("POST /api/v1/auth/passkeys/begin", s.passkeyBegin)
	priv("POST /api/v1/auth/passkeys/finish", s.passkeyFinish)
	priv("DELETE /api/v1/auth/passkeys/{id}", s.passkeyDelete)
	priv("GET /api/v1/auth/factors", s.authFactors)
	priv("PUT /api/v1/auth/methods", s.authMethods)
	priv("POST /api/v1/auth/password", s.setPassword)
	priv("POST /api/v1/auth/username", s.setUsername)
	priv("POST /api/v1/auth/verify/totp", s.limited(s.verifyTOTP))
	priv("POST /api/v1/auth/verify/password", s.limited(s.verifyPassword))
	priv("POST /api/v1/auth/totp/begin", s.totpBegin)
	priv("POST /api/v1/auth/totp/finish", s.limited(s.totpFinish))
	priv("DELETE /api/v1/auth/totp", s.totpRemove)

	priv("GET /api/v1/hosts", s.hosts)
	priv("GET /api/v1/hosts/{name}/metrics", s.hostMetrics)
	priv("GET /api/v1/hosts/{name}/traffic", s.hostTraffic)
	priv("PUT /api/v1/hosts/{name}/traffic", s.setHostTraffic)
	priv("GET /api/v1/tiers", s.tiers)
	priv("PUT /api/v1/tiers/default", s.setDefaultTier)
	priv("PUT /api/v1/tiers/agent-auto", s.setAgentAuto)
	priv("PUT /api/v1/tiers/agents", s.setAgentTiers)
	priv("PUT /api/v1/hosts/{name}/tier", s.setHostTier)
	priv("DELETE /api/v1/hosts/{name}/traffic", s.deleteHostTraffic)
	priv("GET /api/v1/traffic", s.trafficRanking)
	priv("POST /api/v1/hosts", s.createHost)
	priv("POST /api/v1/hosts/onboard", s.onboardHost)
	priv("PUT /api/v1/hosts/{name}", s.updateHost)
	priv("DELETE /api/v1/hosts/{name}", s.deleteHost)
	priv("PUT /api/v1/hosts/{name}/alias", s.saveHostAlias)
	priv("PUT /api/v1/hosts/{name}/billing", s.saveHostBilling)
	priv("POST /api/v1/hosts/{name}/billing/renew", s.renewHost)
	priv("POST /api/v1/hosts/{name}/agent", s.hostAgent)
	priv("GET /api/v1/hosts/{name}/docker", s.hostDocker)
	priv("GET /api/v1/hosts/{name}/env", s.hostEnv)
	priv("GET /api/v1/hosts/{name}/tools", s.hostTools)
	priv("POST /api/v1/hosts/{name}/docker", s.hostDockerInstall)
	priv("POST /api/v1/hosts/{name}/docker/group", s.hostDockerGroup)
	priv("GET /api/v1/hosts/{name}/maint", s.hostMaint)
	priv("POST /api/v1/hosts/{name}/maint", s.hostMaintAction)
	priv("GET /api/v1/hosts/{name}/services", s.hostServices)
	priv("GET /api/v1/hosts/{name}/services/detail", s.hostService)
	priv("POST /api/v1/hosts/{name}/services", s.hostServiceAction)
	priv("GET /api/v1/hosts/{name}/disk", s.hostDisk)
	priv("GET /api/v1/hosts/{name}/disk/files", s.hostDiskFiles)
	priv("GET /api/v1/hosts/{name}/disk/clean", s.hostDiskClean)
	priv("POST /api/v1/hosts/{name}/disk/clean", s.hostDiskCleanRun)
	priv("POST /api/v1/hosts/{name}/reconnect", s.hostReconnect)
	priv("GET /api/v1/hosts/{name}/network", s.hostNetwork)
	priv("GET /api/v1/hosts/{name}/logins", s.hostLogins)
	priv("GET /api/v1/hosts/{name}/checkup", s.hostCheckup)
	priv("GET /api/v1/checkups", s.listCheckups)
	priv("POST /api/v1/hosts/{name}/firewall", s.hostFirewall)
	priv("POST /api/v1/hosts/{name}/ping", s.hostPing)
	priv("GET /api/v1/hosts/{name}/sshcert", s.hostSSHCert)
	priv("POST /api/v1/hosts/{name}/sshcert", s.hostSSHCertAction)
	priv("GET /api/v1/audit-forward", s.auditFwdGet)
	priv("PUT /api/v1/audit-forward", s.auditFwdPut)
	priv("POST /api/v1/hosts/{name}/sites", s.hostSites)
	priv("POST /api/v1/hosts/{name}/certs", s.hostCerts)
	priv("POST /api/v1/hosts/{name}/fail2ban", s.hostFail2ban)
	priv("POST /api/v1/hosts/{name}/tailscale", s.hostTailscale)
	priv("POST /api/v1/hosts/{name}/wireguard", s.hostWireGuard)
	priv("GET /api/v1/hosts/{name}/netlog", s.hostNetLog)
	priv("GET /api/v1/select", s.selectHosts)
	priv("POST /api/v1/classify", s.classify)
	priv("GET /api/v1/requests", s.listRequests)
	priv("POST /api/v1/requests", s.submit)
	priv("GET /api/v1/requests/{id}", s.getRequest)
	priv("GET /api/v1/requests/{id}/steps", s.requestSteps)
	priv("POST /api/v1/requests/{id}/approve", s.approve)
	priv("POST /api/v1/requests/{id}/deny", s.deny)
	priv("POST /api/v1/requests/{id}/cancel", s.cancel)
	priv("GET /api/v1/snippets", s.snippets)
	priv("POST /api/v1/snippets/{name}/render", s.renderSnippet)
	priv("POST /api/v1/snippets", s.createSnippet)
	priv("PUT /api/v1/snippets/{name}", s.updateSnippet)
	priv("DELETE /api/v1/snippets/{name}", s.deleteSnippet)
	priv("GET /api/v1/files", s.listDir)
	priv("GET /api/v1/files/content", s.readFile)
	priv("PUT /api/v1/files/content", s.writeFile)
	priv("GET /api/v1/files/download", s.fileDownload)
	priv("GET /api/v1/files/search", s.fileSearch)
	priv("POST /api/v1/files/upload", s.fileUpload)
	priv("POST /api/v1/files/distribute", s.fileDistribute)
	priv("GET /api/v1/agents/chats", s.agentChatList)
	priv("POST /api/v1/agents/chats", s.agentChatSend)
	priv("GET /api/v1/agents/chats/{id}", s.agentChatGet)
	priv("GET /api/v1/agents/chats/search", s.agentChatFind)
	priv("PUT /api/v1/agents/chats/{id}/title", s.agentChatTitle)
	priv("DELETE /api/v1/agents/chats/{id}", s.agentChatDelete)
	priv("PUT /api/v1/agents/groups", s.agentGroupName)
	priv("GET /api/v1/agents/library", s.agentLibrary)
	priv("GET /api/v1/agents/chats/{id}/file", s.agentChatFile)
	priv("GET /api/v1/agents/models", s.agentModels)
	priv("POST /api/v1/agents/models", s.agentModelsRead)
	priv("GET /api/v1/crew", s.crewInfo)
	priv("PUT /api/v1/crew/cards", s.crewSaveCard)
	priv("DELETE /api/v1/crew/cards/{host}/{kind}", s.crewDeleteCard)
	priv("PUT /api/v1/crew/main", s.crewSetMain)
	priv("DELETE /api/v1/crew/main/next", s.crewNextDrop)
	priv("POST /api/v1/crew/bots", s.botCreate)
	priv("PUT /api/v1/crew/bots/{host}/{profile}", s.botUpdate)
	priv("DELETE /api/v1/crew/bots/{host}/{profile}", s.botDelete)
	priv("GET /api/v1/crew/bots/{host}/{profile}/memory", s.botMemory)
	priv("GET /api/v1/crew/bots/{host}/{profile}/tasks", s.botTaskList)
	priv("POST /api/v1/crew/bots/{host}/{profile}/tasks", s.botTaskSave)
	priv("PUT /api/v1/crew/bots/{host}/{profile}/tasks/{id}", s.botTaskSave)
	priv("DELETE /api/v1/crew/bots/{host}/{profile}/tasks/{id}", s.botTaskDelete)
	priv("GET /api/v1/crew/memory", s.crewMemory)
	priv("GET /api/v1/files/collect", s.fileCollect)
	priv("GET /api/v1/files/collect/download", s.fileCollectDownload)
	priv("GET /api/v1/audit", s.auditList)
	priv("GET /api/v1/audit/verify", s.auditVerify)
	priv("GET /api/v1/speedtest", s.speedtestList)
	priv("POST /api/v1/speedtest", s.speedtestRun)
	priv("POST /api/v1/speedtest/check", s.speedtestCheck)
	priv("GET /api/v1/speedtest/retention", s.speedtestRetention)
	priv("PUT /api/v1/speedtest/retention", s.speedtestRetention)
	priv("POST /api/v1/speedtest/delete", s.speedtestDelete)
	priv("GET /api/v1/speedtest/report", s.speedtestReport)
	priv("GET /api/v1/speedtest/servers", s.speedtestServers)
	priv("PUT /api/v1/speedtest/ookla", s.speedtestOokla)
	priv("GET /api/v1/speedtest/geo", s.speedtestGeo)
	priv("PUT /api/v1/speedtest/geo", s.speedtestGeoSetting)
	priv("GET /api/v1/speedtest/routes", s.speedtestTargets)
	priv("PUT /api/v1/speedtest/routes", s.speedtestTargets)
	priv("GET /api/v1/speedtest/client", s.speedClientInfo)
	priv("GET /api/v1/speedtest/client/ping", s.speedClientPing)
	priv("GET /api/v1/speedtest/client/down", s.speedClientDown)
	mux.Handle("POST /api/v1/speedtest/client/up", s.apiN(s.speedClientUp, true, clientUpLimit))
	priv("POST /api/v1/speedtest/client/run", s.speedClientRun)
	priv("POST /api/v1/leak/start", s.leakStart)
	priv("GET /api/v1/leak/result", s.leakResult)
	priv("GET /api/v1/schedules", s.listSchedules)
	priv("POST /api/v1/schedules", s.saveSchedule)
	priv("PUT /api/v1/schedules/{id}", s.saveSchedule)
	priv("DELETE /api/v1/schedules/{id}", s.deleteSchedule)
	priv("POST /api/v1/schedules/{id}/run", s.runSchedule)
	priv("POST /api/v1/schedules/{id}/approve", s.approveSchedule)
	priv("DELETE /api/v1/schedules/{id}/approve", s.revokeSchedule)
	priv("GET /api/v1/leak/dns", s.leakDNSGet)
	priv("PUT /api/v1/leak/dns", s.leakDNSPut)
	priv("POST /api/v1/leak/dns/host", s.leakDNSHost)
	priv("GET /api/v1/speedtest/client/nets", s.speedClientNets)
	priv("PUT /api/v1/speedtest/client/result", s.speedClientResult)
	priv("GET /api/v1/system/retention", s.retention)
	priv("PUT /api/v1/system/retention", s.retention)
	priv("GET /api/v1/audit/archive", s.auditArchiveView)
	priv("PUT /api/v1/audit/archive", s.auditArchiveSet)
	priv("POST /api/v1/audit/archive/run", s.auditArchiveRun)
	priv("GET /api/v1/panel/backup", s.panelBackupGet)
	priv("PUT /api/v1/panel/backup", s.panelBackupPut)
	priv("POST /api/v1/panel/backup/run", s.panelBackupNow)
	priv("DELETE /api/v1/panel/backup/{name}", s.panelBackupDelete)
	priv("GET /api/v1/audit/routine", s.auditRoutine)
	priv("PUT /api/v1/audit/routine", s.auditRoutine)
	priv("GET /api/v1/system", s.system)
	priv("POST /api/v1/system/pause", s.pause)
	priv("POST /api/v1/system/resume", s.resume)
	priv("POST /api/v1/system/revoke-sessions", s.revokeSessions)
	priv("POST /api/v1/system/reload", s.reload)
	priv("GET /api/v1/secrets", s.listSecrets)
	priv("PUT /api/v1/secrets/ssh", s.putSSHSecret)
	priv("DELETE /api/v1/secrets", s.deleteSecret)
	priv("GET /api/v1/system/self", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, s.Self()) })
	priv("GET /api/v1/system/update", s.updateStatus)
	priv("PUT /api/v1/system/update", s.updateSet)
	priv("POST /api/v1/system/update/check", s.updateCheck)
	priv("POST /api/v1/system/update/apply", s.updateApply)
	priv("GET /api/v1/notify", s.notifyList)
	priv("GET /api/v1/notify/webpush", s.notifyPushKey)
	priv("POST /api/v1/notify", s.notifySave)
	priv("PUT /api/v1/notify/{id}", s.notifySave)
	priv("DELETE /api/v1/notify/{id}", s.notifyDelete)
	priv("POST /api/v1/notify/{id}/test", s.notifyTest)
	priv("GET /api/v1/alert-lines", s.alertLines)
	priv("PUT /api/v1/alert-lines", s.alertLines)
	priv("PUT /api/v1/hosts/{name}/site-check", s.siteCheckSwitch)
	priv("PUT /api/v1/hosts/{name}/maintenance", s.hostMaintenance)
	priv("DELETE /api/v1/hosts/{name}/maintenance", s.hostMaintenance)
	priv("GET /api/v1/chatbot", s.chatGet)
	priv("PUT /api/v1/chatbot", s.chatPut)
	priv("POST /api/v1/chatbot/pair", s.chatPair)
	priv("DELETE /api/v1/chatbot/binding", s.chatUnbind)
	priv("GET /api/v1/system/panel", s.panel)
	priv("PUT /api/v1/system/panel", s.savePanel)
	priv("POST /api/v1/system/restart", s.restart)
	priv("GET /api/v1/containers", s.containers)
	priv("GET /api/v1/containers/updates", s.containerUpdates)
	priv("GET /api/v1/containers/logs", s.containerLogs)
	priv("GET /api/v1/containers/volumes", s.containerVolumes)
	priv("GET /api/v1/containers/inspect", s.containerInspect)
	priv("POST /api/v1/containers/action", s.containerAct)
	priv("GET /api/v1/apps", s.appCatalog)
	priv("GET /api/v1/apps/installed", s.appInstalled)
	priv("GET /api/v1/apps/models", s.appModelList)
	priv("GET /api/v1/apps/reveal", s.appReveal)
	priv("PUT /api/v1/apps/panel", s.appPanelSet)
	priv("POST /api/v1/apps/install", s.appInstall)
	priv("POST /api/v1/apps/action", s.appAction)
	priv("POST /api/v1/apps/configure", s.appConfigure)
	priv("POST /api/v1/apps/migrate", s.appMigrate)
	priv("POST /api/v1/apps/backup", s.appBackup)
	priv("POST /api/v1/apps/backup/copy", s.appBackupCopy)
	priv("POST /api/v1/apps/expose", s.appExpose)
	priv("POST /api/v1/dns", s.dnsLookup)
	priv("POST /api/v1/apps/sso", s.appSSO)
	priv("POST /api/v1/apps/mcp", s.appMCP)
	priv("POST /api/v1/apps/aleph-resources", s.appAlephResources)
	priv("GET /api/v1/apps/assistant-binding", s.assistantBinding)
	priv("POST /api/v1/apps/assistant-binding", s.assistantBindingSet)
	priv("GET /api/v1/apps/memory", s.appMemory)
	priv("POST /api/v1/apps/memory", s.appMemorySet)
	priv("POST /api/v1/apps/agentapi", s.appAgentAPI)
	priv("GET /api/v1/apps/autoupdate", s.appAutoStatus)
	priv("PUT /api/v1/apps/autoupdate", s.appAutoSet)
	priv("POST /api/v1/apps/autoupdate/check", s.appAutoCheck)
	priv("POST /api/v1/apps/auto/approve", s.appAutoApprove)
	priv("PUT /api/v1/apps/autoupdate/exec", s.appAutoExec)
	priv("POST /api/v1/apps/auto/l2", s.appAutoL2)
	priv("PUT /api/v1/apps/autoupdate/options", s.appAutoOptions)
	priv("GET /api/v1/appsecrets", s.listAppSecrets)
	priv("PUT /api/v1/appsecrets", s.putAppSecret)
	priv("DELETE /api/v1/appsecrets", s.deleteAppSecret)
	priv("GET /api/v1/registries", s.listRegistries)
	priv("PUT /api/v1/registries", s.putRegistry)
	priv("DELETE /api/v1/registries", s.deleteRegistry)
	mux.Handle("POST /api/v1/uploads", s.apiN(s.upload, true, maxUpload))
	priv("POST /api/v1/terminal", s.openTerminal)
	priv("GET /api/v1/terminal/{id}/ws", s.terminalWS)
	priv("GET /api/v1/terminal/{id}/recording", s.terminalRecording)
	priv("GET /api/v1/stream", s.stream)
	priv("GET /api/v1/mcp/tokens", s.mcpTokens)
	priv("POST /api/v1/mcp/tokens", s.mcpTokenCreate)
	priv("DELETE /api/v1/mcp/tokens/{id}", s.mcpTokenRevoke)

	// MCP 入口：外部 AI 助手用 MCP 令牌连进来，只能查看和提交，批准仍然在网页上。
	priv("GET /api/v1/metrics-token", s.promTokenGet)
	priv("POST /api/v1/metrics-token", s.promTokenCreate)
	priv("DELETE /api/v1/metrics-token", s.promTokenDelete)
	mux.Handle("GET /metrics", s.guard(s.promServe, authMetrics, 1<<10))
	mux.Handle("POST /mcp", s.apiMCP(s.mcpServe))
	mux.Handle("GET /mcp", s.apiMCP(s.mcpNoStream))
	mux.Handle("DELETE /mcp", s.apiMCP(s.mcpNoStream))

	// 会话入口：所有者自己的另一个应用用会话令牌接进“助手”的会话，见 chatlink.go。
	priv("GET /api/v1/chat-tokens", s.chatTokens)
	priv("POST /api/v1/chat-tokens", s.chatTokenCreate)
	priv("DELETE /api/v1/chat-tokens/{id}", s.chatTokenRevoke)
	mux.Handle("GET /chatlink/v1/agents", s.apiLink(s.linkAgents))
	mux.Handle("GET /chatlink/v1/models", s.apiLink(s.linkModels))
	mux.Handle("POST /chatlink/v1/bots", s.apiLink(s.linkBotCreate))
	mux.Handle("GET /chatlink/v1/bots/{host}/{profile}", s.apiLink(s.linkBotGet))
	mux.Handle("PUT /chatlink/v1/bots/{host}/{profile}", s.apiLink(s.linkBotUpdate))
	mux.Handle("GET /chatlink/v1/chats", s.apiLink(s.linkChats))
	mux.Handle("POST /chatlink/v1/chats", s.apiLink(s.linkSend))
	mux.Handle("POST /chatlink/v1/proactive", s.apiLink(s.linkProactive))
	mux.Handle("POST /chatlink/v1/proactive/send", s.apiLink(s.linkProactiveSend))
	mux.Handle("GET /chatlink/v1/chats/search", s.apiLink(s.agentChatFind))
	mux.Handle("GET /chatlink/v1/library", s.apiLink(s.agentLibrary))
	mux.Handle("GET /chatlink/v1/chats/{id}", s.apiLink(s.linkChat))
	mux.Handle("PUT /chatlink/v1/chats/{id}/title", s.apiLink(s.linkTitle))
	mux.Handle("PUT /chatlink/v1/groups", s.apiLink(s.agentGroupName))
	mux.Handle("POST /chatlink/v1/chats/{id}/stop", s.apiLink(s.linkStop))
	mux.Handle("GET /chatlink/v1/chats/{id}/file", s.apiLink(s.agentChatFile))

	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeErr(w, http.StatusNotFound, "接口不存在")
	})
	mux.Handle("/", s.static())
	return s.headers(mux)
}

// linkAgentPath 是给别的应用开启 Agent 接口服务的页面（web/src/pages/AgentLink.tsx）。
const linkAgentPath = "/link/agent"

// headers 给所有响应加安全头。内容安全策略禁止内联脚本和一切第三方来源。
func (s *Server) headers(next http.Handler) http.Handler {
	const csp = "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; " +
		"connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'; object-src 'none'"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		limitBody(w, r)
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		if r.URL.Path == linkAgentPath {
			// 这一页由别的应用（比如 Aleph）打开，要靠 window.opener 和它互发消息；same-origin 会切断 opener。
			// 只对这一个地址放开，别的页面不变。页面自己核对消息来源，并先让所有者确认是谁在请求。
			h.Set("Cross-Origin-Opener-Policy", "unsafe-none")
		}
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		if s.secure {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		next.ServeHTTP(w, r)
	})
}

// bodyWait 是收请求体时，等下一段最多等多久。
var bodyWait = 30 * time.Second

// limitBody 不让人只发请求头、不发完请求体地一直占着连接。每收一段重新计时，所以慢网络上传大文件不受影响。
// 放在最外层：首页、没有的地址、没登录就被拒绝的请求也会等请求体，一样要管。
func limitBody(w http.ResponseWriter, r *http.Request) {
	if r.ContentLength == 0 || r.Body == nil || r.Body == http.NoBody {
		return
	}
	rc := http.NewResponseController(w)
	// 处理函数一次都不读的，服务器回复之前会自己去读剩下的，也靠这个时限。
	if rc.SetReadDeadline(time.Now().Add(bodyWait)) == nil {
		r.Body = &timedBody{r.Body, rc}
	}
}

type timedBody struct {
	io.ReadCloser
	rc *http.ResponseController
}

func (b *timedBody) Read(p []byte) (int, error) {
	b.rc.SetReadDeadline(time.Now().Add(bodyWait)) // 每次去读时重新计时：自己这边写磁盘写得慢，不算对方没发
	n, err := b.ReadCloser.Read(p)
	if err == io.EOF {
		b.rc.SetReadDeadline(time.Time{}) // 收完了，后面处理多久都行
	}
	return n, err // 没收完、等超时的都不取消时限：服务器收尾时还会去读剩下的，取消了又会一直等
}

// api 包装一个接口：限制请求体、校验来源、（需要时）校验会话。
func (s *Server) api(h http.HandlerFunc, needAuth bool) http.Handler {
	return s.apiN(h, needAuth, 2<<20)
}

// apiN 和 api 一样，只是请求体上限可调（镜像包上传用）。
func (s *Server) apiN(h http.HandlerFunc, needAuth bool, limit int64) http.Handler {
	mode := authNone
	if needAuth {
		mode = authSession
	}
	return s.guard(h, mode, limit)
}

// apiMCP 是 MCP 入口的包装：同一套请求体上限和来源校验，只是认证用 MCP 令牌而不是会话 Cookie。
func (s *Server) apiMCP(h http.HandlerFunc) http.Handler {
	return s.guard(h, authMCP, 1<<20)
}

type authMode int

const (
	authNone    authMode = iota // 不需要登录
	authSession                 // 网页会话（Cookie）
	authMCP                     // MCP 令牌（Authorization: Bearer），只给 /mcp 用
	authMetrics                 // 指标令牌（Authorization: Bearer），只给 GET /metrics 用
	authLink                    // 会话令牌（Authorization: Bearer），只给 /chatlink 用
)

// apiLink 是会话入口的包装，和 MCP 入口一样，认证用会话令牌。
func (s *Server) apiLink(h http.HandlerFunc) http.Handler {
	return s.guard(h, authLink, 64<<10)
}

// guard 是所有接口共用的包装：限制请求体、校验来源、认证。
func (s *Server) guard(h http.HandlerFunc, mode authMode, limit int64) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		w, finish := zipJSON(w, r) // 放在上一行之后：请求体超限时，它要用原来的 w 断开连接
		defer finish()
		if mode == authMCP || mode == authLink {
			// MCP 客户端、接进会话的应用都不是浏览器，不带 Origin；带了就必须是本站（防 DNS 重绑定，MCP 规范也这样要求）。
			// 认证只认请求头里的令牌，浏览器跨站发不出这个头，也就不需要 X-Hostower。不读 Cookie。
			if o := r.Header.Get("Origin"); o != "" && !s.origins[o] {
				writeErr(w, http.StatusForbidden, "来源校验失败")
				return
			}
			tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			lookup, lim, from, bad := s.Auth.LookupMCPToken, s.mcpLimiter, "mcp:", "MCP 令牌无效或已过期"
			if mode == authLink {
				lookup, lim, from, bad = s.Auth.LookupChatToken, s.linkLimiter, "chatlink:", "会话令牌无效或已过期"
			}
			t, err := lookup(strings.TrimSpace(tok))
			if !ok || err != nil || t.Role != "owner" {
				// 认证失败按来源限速，免得被拿来试令牌。
				if !s.limiter.allow(from + sourceKey(s.clientIP(r))) {
					w.Header().Set("Retry-After", "60")
					writeErr(w, http.StatusTooManyRequests, "尝试过于频繁，请稍后再试")
					return
				}
				w.Header().Set("WWW-Authenticate", `Bearer realm="hostower"`)
				writeErr(w, http.StatusUnauthorized, bad)
				return
			}
			if !lim.allow(t.ID) {
				w.Header().Set("Retry-After", "60")
				writeErr(w, http.StatusTooManyRequests, "调用太频繁了，请一分钟后再试")
				return
			}
			if mode == authLink {
				r = r.WithContext(context.WithValue(r.Context(), linkKey{}, t))
			} else {
				r = r.WithContext(context.WithValue(r.Context(), mcpKey{}, t))
			}
			h(w, r)
			return
		}
		if mode == authMetrics {
			// 抓取指标的不是浏览器：和 MCP 一样，带了 Origin 就必须是本站；只认请求头里的令牌，不读 Cookie。
			if o := r.Header.Get("Origin"); o != "" && !s.origins[o] {
				writeErr(w, http.StatusForbidden, "来源校验失败")
				return
			}
			if !s.promAuthorized(r) {
				if !s.limiter.allow("metrics:" + sourceKey(s.clientIP(r))) {
					w.Header().Set("Retry-After", "60")
					writeErr(w, http.StatusTooManyRequests, "尝试过于频繁，请稍后再试")
					return
				}
				w.Header().Set("WWW-Authenticate", `Bearer realm="hostower"`)
				writeErr(w, http.StatusUnauthorized, "指标令牌无效")
				return
			}
			if !s.promLimiter.allow("metrics") {
				w.Header().Set("Retry-After", "60")
				writeErr(w, http.StatusTooManyRequests, "调用太频繁了，请一分钟后再试")
				return
			}
			h(w, r)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			// 写请求必须来自本站页面（访问地址或备用地址）：校验 Origin，并要求一个表单发不出来的自定义头。
			if !s.origins[r.Header.Get("Origin")] || r.Header.Get("X-Hostower") != "1" {
				writeErr(w, http.StatusForbidden, "来源校验失败")
				return
			}
		}
		if mode == authSession {
			var token string
			if c, err := r.Cookie(cookieName); err == nil {
				token = c.Value
			}
			sess, err := s.Auth.Lookup(token)
			if err != nil {
				writeErr(w, http.StatusUnauthorized, "未登录")
				return
			}
			s.Auth.Touch(sess, s.client(r))
			r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, sess))
		}
		h(w, r)
	})
}

func (s *Server) limited(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key := sourceKey(s.clientIP(r))
		if sess := sessionOf(r); sess != nil {
			// 已经登录的按会话算：看着是同一个来源的人（同一个出口，或者代理没带上真实地址）刷登录页，不能连带让所有者验证不了身份。
			key = "session:" + sess.TokenHash
		}
		if !s.limiter.allow(key) {
			w.Header().Set("Retry-After", "60")
			writeErr(w, http.StatusTooManyRequests, "尝试过于频繁，请稍后再试")
			return
		}
		h(w, r)
	}
}

// sourceKey 是限速时认的来源：IPv4 用整个地址；IPv6 一家就有一个 /64，按网段算，不然换着地址试等于没限。
func sourceKey(ip string) string {
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return ip
	}
	if a = a.Unmap(); a.Is4() {
		return a.String()
	}
	return netcfg.SourceNet(a)
}

// clientIP 是这个请求从哪里来。前面有反向代理时取它加在最后的那个地址；前面的是对方自己写的，不可信。
// 有的代理（例如 HAProxy）另起一行写，不和对方带来的合在一起，所以要看最后一行，不能只看第一行。
func (s *Server) clientIP(r *http.Request) string {
	if s.TrustProxy {
		if lines := r.Header.Values("X-Forwarded-For"); len(lines) > 0 {
			last := lines[len(lines)-1]
			if ip := strings.TrimSpace(last[strings.LastIndex(last, ",")+1:]); ip != "" {
				return ip
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (s *Server) setSession(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: token, Path: "/", HttpOnly: true, Secure: s.secure,
		SameSite: http.SameSiteStrictMode, MaxAge: int(s.Auth.SessionTTL().Seconds()),
	})
}

func (s *Server) clearSession(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", HttpOnly: true, Secure: s.secure, SameSite: http.SameSiteStrictMode, MaxAge: -1})
}

// auditErr 和 audit 一样，但把写入失败交给调用方：要求“写不进审计就中止”的操作用它。
func (s *Server) auditErr(r *http.Request, e audit.Entry) error {
	if e.Entry == "" {
		e.Entry = "web"
	}
	if sess := sessionOf(r); sess != nil && e.Actor == "" {
		e.Actor = sess.User.Name
	}
	if e.Detail == nil {
		e.Detail = map[string]any{}
	}
	e.Detail["ip"] = s.clientIP(r)
	_, err := s.Kernel.Audit().Append(r.Context(), e)
	if err != nil {
		s.Log.Error("写审计失败", "err", err)
	}
	return err
}

func (s *Server) audit(r *http.Request, e audit.Entry) {
	if e.Entry == "" {
		e.Entry = "web"
	}
	if sess := sessionOf(r); sess != nil && e.Actor == "" {
		e.Actor = sess.User.Name
	}
	if e.Detail == nil {
		e.Detail = map[string]any{}
	}
	e.Detail["ip"] = s.clientIP(r)
	if _, err := s.Kernel.Audit().Append(r.Context(), e); err != nil {
		s.Log.Error("写审计失败", "err", err)
	}
}

// static 提供内嵌的前端；未知路径回退到 index.html（单页应用）。
func (s *Server) static() http.Handler {
	if s.Web == nil {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusServiceUnavailable)
			w.Write([]byte("前端还没有构建：在 web/ 目录下运行 npm install && npm run build，然后重新编译。\n"))
		})
	}
	files := http.FileServerFS(s.Web)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p == "" {
			p = "index.html"
		}
		if _, err := fs.Stat(s.Web, p); err != nil {
			p = "index.html"
		}
		if strings.HasPrefix(p, "assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		if webfiles.Serve(w, r, s.Web, p) {
			return
		}
		r2 := r.Clone(r.Context())
		r2.URL.Path = "/" + p
		if p == "index.html" {
			// FileServer 会把 /index.html 重定向到 /，这里直接读出来。
			data, err := fs.ReadFile(s.Web, "index.html")
			if err != nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write(data)
			return
		}
		files.ServeHTTP(w, r2)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// fail 把内核和认证的错误映射成状态码。
func fail(w http.ResponseWriter, err error) {
	status := http.StatusBadRequest
	switch {
	case errors.Is(err, kernel.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, kernel.ErrForbidden), errors.Is(err, kernel.ErrNotAllowed), errors.Is(err, kernel.ErrHumanOnly),
		errors.Is(err, kernel.ErrL2WebOnly), errors.Is(err, kernel.ErrTierOwner), errors.Is(err, kernel.ErrScheduleOwner), errors.Is(err, kernel.ErrScheduleL3), errors.Is(err, auth.ErrBadToken), errors.Is(err, auth.ErrNotDev), errors.Is(err, auth.ErrMethodDisabled):
		status = http.StatusForbidden
	case errors.Is(err, kernel.ErrPaused):
		status = http.StatusServiceUnavailable
	case errors.Is(err, kernel.ErrNotPending), errors.Is(err, kernel.ErrExpired), errors.Is(err, kernel.ErrDigest), errors.Is(err, kernel.ErrScheduleRunning):
		status = http.StatusConflict
	case errors.Is(err, kernel.ErrReauth):
		status = http.StatusPreconditionRequired
	case errors.Is(err, errBotSave):
		status = http.StatusInternalServerError
	case errors.Is(err, auth.ErrBusy):
		status = http.StatusTooManyRequests
		w.Header().Set("Retry-After", "5")
	case errors.Is(err, auth.ErrUnauthorized), errors.Is(err, auth.ErrVerification), errors.Is(err, auth.ErrCeremony),
		errors.Is(err, auth.ErrBadPassword), errors.Is(err, auth.ErrBadCode):
		status = http.StatusUnauthorized
	}
	writeErr(w, status, err.Error())
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return false
	}
	return true
}

// limiter 是按来源的固定窗口限速。
type limiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	hits   map[string]*hit
	sweep  time.Time // 下次什么时候清过期的
}

type hit struct {
	n     int
	reset time.Time
}

func newLimiter(max int, window time.Duration) *limiter {
	return &limiter{max: max, window: window, hits: map[string]*hit{}}
}

func (l *limiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if len(l.hits) > 10000 && now.After(l.sweep) { // 隔一阵清一次，不在每个请求里把整张表过一遍
		l.sweep = now.Add(l.window / 4)
		for k, h := range l.hits {
			if now.After(h.reset) {
				delete(l.hits, k)
			}
		}
	}
	h := l.hits[key]
	if h == nil || now.After(h.reset) {
		l.hits[key] = &hit{n: 1, reset: now.Add(l.window)}
		return true
	}
	h.n++
	return h.n <= l.max
}

func contextWithTimeout(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, d)
}
