// Package store 打开嵌入式 SQLite 并按序执行结构迁移。
// 运行时代码只认识当前结构：旧数据在启动时一次性迁移，热路径上没有兼容分支。
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// migrations 只增不改：新版本在末尾追加，下标 + 1 就是结构版本号。
var migrations = []string{
	// v1
	`
CREATE TABLE audit (
	seq       INTEGER PRIMARY KEY,
	ts        TEXT    NOT NULL,
	version   INTEGER NOT NULL,
	prev_hash TEXT    NOT NULL,
	hash      TEXT    NOT NULL,
	body      TEXT    NOT NULL
);
CREATE TRIGGER audit_no_update BEFORE UPDATE ON audit
BEGIN SELECT RAISE(ABORT, 'audit is append-only'); END;
CREATE TRIGGER audit_no_delete BEFORE DELETE ON audit
BEGIN SELECT RAISE(ABORT, 'audit is append-only'); END;

CREATE TABLE requests (
	id         TEXT PRIMARY KEY,
	created_at TEXT NOT NULL,
	state      TEXT NOT NULL,
	body       TEXT NOT NULL
);
CREATE INDEX requests_created ON requests (created_at DESC);

CREATE TABLE users (
	id         TEXT PRIMARY KEY,
	name       TEXT NOT NULL UNIQUE,
	role       TEXT NOT NULL,
	created_at TEXT NOT NULL
);
CREATE TABLE passkeys (
	id         BLOB PRIMARY KEY,
	user_id    TEXT NOT NULL REFERENCES users (id),
	name       TEXT NOT NULL,
	credential TEXT NOT NULL,
	created_at TEXT NOT NULL
);
CREATE TABLE sessions (
	token_hash TEXT PRIMARY KEY,
	user_id    TEXT NOT NULL REFERENCES users (id),
	created_at TEXT NOT NULL,
	expires_at TEXT NOT NULL
);
CREATE TABLE secrets (
	name        TEXT PRIMARY KEY,
	wrapped_key BLOB NOT NULL,
	ciphertext  BLOB NOT NULL,
	updated_at  TEXT NOT NULL
);
CREATE TABLE known_hosts (
	host     TEXT PRIMARY KEY,
	key      TEXT NOT NULL,
	added_at TEXT NOT NULL
);
CREATE TABLE settings (
	key   TEXT PRIMARY KEY,
	value TEXT NOT NULL
);
`,
	// v2：在页面上管理的主机（配置文件里的主机不进数据库）
	`
CREATE TABLE hosts (
	name       TEXT PRIMARY KEY,
	body       TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
`,
	// v3：在页面上管理的 Snippet（正文是和文件相同格式的 YAML）
	`
CREATE TABLE snippets (
	name       TEXT PRIMARY KEY,
	body       TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
`,
	// v4：指标历史。res 是桶宽（秒）：60 是分钟级，900 是 15 分钟级。
	`
CREATE TABLE metrics (
	host TEXT    NOT NULL,
	res  INTEGER NOT NULL,
	ts   INTEGER NOT NULL,
	cpu  REAL, mem REAL, disk REAL, load REAL, swap REAL, rx REAL, tx REAL,
	PRIMARY KEY (host, res, ts)
) WITHOUT ROWID;
`,
	// v5：更多指标——缓存占比、5/15 分钟负载、磁盘读写速率、温度
	`
ALTER TABLE metrics ADD COLUMN cache  REAL NOT NULL DEFAULT 0;
ALTER TABLE metrics ADD COLUMN load5  REAL NOT NULL DEFAULT 0;
ALTER TABLE metrics ADD COLUMN load15 REAL NOT NULL DEFAULT 0;
ALTER TABLE metrics ADD COLUMN dr     REAL NOT NULL DEFAULT 0;
ALTER TABLE metrics ADD COLUMN dw     REAL NOT NULL DEFAULT 0;
ALTER TABLE metrics ADD COLUMN temp   REAL NOT NULL DEFAULT 0;
`,
	// v6：通知渠道（令牌、密码等机密不在这里，在凭据存储里）
	`
CREATE TABLE notify_channels (
	id         TEXT PRIMARY KEY,
	body       TEXT NOT NULL,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
`,
	// v7：测速结果（从测速请求的输出里解析出来，每台主机只留最近的一些）
	`
CREATE TABLE speedtests (
	request_id TEXT    NOT NULL,
	host       TEXT    NOT NULL,
	ts         INTEGER NOT NULL,
	ping_ms    REAL    NOT NULL DEFAULT 0,
	down_bps   REAL    NOT NULL DEFAULT 0,
	up_bps     REAL    NOT NULL DEFAULT 0,
	size_mb    INTEGER NOT NULL DEFAULT 0,
	error      TEXT    NOT NULL DEFAULT '',
	PRIMARY KEY (request_id, host)
);
CREATE INDEX speedtests_host_ts ON speedtests (host, ts);
`,
	// v8：审计归档。检查点只追加；审计记录只有“已经归档、在最新检查点之前”的才能删除，其余照旧禁止。
	`
CREATE TABLE audit_checkpoints (
	upto       INTEGER PRIMARY KEY,
	hash       TEXT    NOT NULL,
	first      INTEGER NOT NULL,
	file       TEXT    NOT NULL,
	sha256     TEXT    NOT NULL,
	records    INTEGER NOT NULL,
	created_at TEXT    NOT NULL
);
CREATE TRIGGER audit_checkpoints_no_update BEFORE UPDATE ON audit_checkpoints
BEGIN SELECT RAISE(ABORT, 'audit checkpoints are append-only'); END;
CREATE TRIGGER audit_checkpoints_no_delete BEFORE DELETE ON audit_checkpoints
BEGIN SELECT RAISE(ABORT, 'audit checkpoints are append-only'); END;
DROP TRIGGER audit_no_delete;
CREATE TRIGGER audit_no_delete BEFORE DELETE ON audit
WHEN OLD.seq > COALESCE((SELECT MAX(upto) FROM audit_checkpoints), 0)
BEGIN SELECT RAISE(ABORT, 'audit is append-only (only archived records may be removed)'); END;
`,
	// v9：会话记下登录方式（passkey、oidc、dev），界面上显示“用什么登录的”。之前的会话都是 Passkey 登录的。
	`
ALTER TABLE sessions ADD COLUMN method TEXT NOT NULL DEFAULT 'passkey';
`,
	// v10：密码和动态码。密码只存 Argon2id 哈希；动态码的密钥存在凭据存储里（信封加密），这里只记引用和最后用过的时间步，防止同一个码用两次。
	`
CREATE TABLE user_passwords (
	user_id    TEXT PRIMARY KEY REFERENCES users (id),
	hash       TEXT    NOT NULL,
	initial    INTEGER NOT NULL DEFAULT 0,
	updated_at TEXT    NOT NULL
);
CREATE TABLE user_totp (
	user_id    TEXT PRIMARY KEY REFERENCES users (id),
	secret_ref TEXT    NOT NULL,
	last_step  INTEGER NOT NULL DEFAULT 0,
	created_at TEXT    NOT NULL
);
`,
	// v11：测速报告的明细（每次连接的各段耗时、传输量和用时、出口和节点信息），JSON，带 "v" 版本号。之前的结果没有明细，留空。
	`
ALTER TABLE speedtests ADD COLUMN detail TEXT NOT NULL DEFAULT '';
`,
	// v12：通知渠道的语言代码和界面统一（web/src/locales/languages.json）：简体中文从 "zh" 改成 "zh-CN"。
	`
UPDATE notify_channels SET body = json_set(body, '$.lang', 'zh-CN') WHERE json_extract(body, '$.lang') = 'zh' OR json_extract(body, '$.lang') IS NULL;
`,
	// v13：测速记下用的方式（ookla、cloudflare）和 Ookla 的服务器名。之前的结果都是 Cloudflare 测的。
	`
ALTER TABLE speedtests ADD COLUMN method TEXT NOT NULL DEFAULT 'cloudflare';
ALTER TABLE speedtests ADD COLUMN server TEXT NOT NULL DEFAULT '';
`,
	// v14：测速记下线程（single、multi）和 IP 协议（4、6，空是自动）。之前的结果没有记，留空。
	`
ALTER TABLE speedtests ADD COLUMN threads TEXT NOT NULL DEFAULT '';
ALTER TABLE speedtests ADD COLUMN ip TEXT NOT NULL DEFAULT '';
`,
	// v15：月流量。按“主机 × 日期（面板时区）× 网卡”记字节数；另存每块网卡上次见到的累计计数器和主机开机时长，
	// 面板重启或断线之后接着算。配额设置是 JSON（带 "v" 版本号）；已经发过的流量告警按周期记下，每档只发一次。
	// 两个新的流量通知默认订阅，已有的通知渠道也加上。
	`
CREATE TABLE traffic_daily (
	host  TEXT NOT NULL,
	day   TEXT NOT NULL,
	iface TEXT NOT NULL,
	rx    REAL NOT NULL DEFAULT 0,
	tx    REAL NOT NULL DEFAULT 0,
	PRIMARY KEY (host, day, iface)
) WITHOUT ROWID;
CREATE TABLE traffic_counters (
	host  TEXT    NOT NULL,
	iface TEXT    NOT NULL,
	up    REAL    NOT NULL,
	ts    INTEGER NOT NULL,
	rx    REAL    NOT NULL,
	tx    REAL    NOT NULL,
	PRIMARY KEY (host, iface)
) WITHOUT ROWID;
CREATE TABLE traffic_quotas (
	host       TEXT PRIMARY KEY,
	body       TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE TABLE traffic_alerts (
	host   TEXT    NOT NULL,
	period TEXT    NOT NULL,
	level  TEXT    NOT NULL,
	ts     INTEGER NOT NULL,
	PRIMARY KEY (host, period, level)
) WITHOUT ROWID;
UPDATE notify_channels SET body = json_insert(json_insert(body, '$.events[#]', 'traffic.quota'), '$.events[#]', 'traffic.forecast')
WHERE json_type(body, '$.events') = 'array';
`,
	// v16：资源告警（磁盘、内存、CPU）。resource_alerts 是已经告警、还没恢复的项，面板重启后不重发；已有的通知渠道加上三个新事件。
	`
CREATE TABLE resource_alerts (
	host TEXT    NOT NULL,
	kind TEXT    NOT NULL,
	ts   INTEGER NOT NULL,
	PRIMARY KEY (host, kind)
) WITHOUT ROWID;
UPDATE notify_channels SET body = json_insert(json_insert(json_insert(body, '$.events[#]', 'host.disk'), '$.events[#]', 'host.memory'), '$.events[#]', 'host.cpu')
WHERE json_type(body, '$.events') = 'array';
`,
	// v17：MCP 令牌。所有者在网页上签发，给外部 AI 助手连 /mcp 用；只存令牌的 SHA-256 摘要，令牌本体只在签发时显示一次。
	// expires_at 为空表示永久；last_used_at 为空表示还没用过。
	`
CREATE TABLE mcp_tokens (
	id           TEXT PRIMARY KEY,
	user_id      TEXT NOT NULL REFERENCES users (id),
	name         TEXT NOT NULL UNIQUE,
	token_hash   TEXT NOT NULL UNIQUE,
	created_at   TEXT NOT NULL,
	expires_at   TEXT NOT NULL DEFAULT '',
	last_used_at TEXT NOT NULL DEFAULT ''
);
`,
	// v18：“这台设备”测速里浏览器量的数字（延迟、下载、上传）和贴进来的去程路由，按请求存一份 JSON（带版本号）。
	// 回程路由和别的测速一样在 speedtests 里；对应的测速结果删掉后，这里的也跟着删。
	`
CREATE TABLE speedtest_clients (
	request_id TEXT PRIMARY KEY,
	ts         INTEGER NOT NULL,
	data       TEXT NOT NULL
);
`,
	// v19：面板的默认监听端口从 18443 换成 8693。已经在用的面板（有用户了）如果没在“设置 → 面板”里设过监听地址，
	// 就把原来的默认值记成它的设置：升级后端口不变，指向它的反向代理和书签不用改。新装的面板库里还没有用户，用新的默认值。
	`
INSERT INTO settings (key, value)
SELECT 'panel.listen', '127.0.0.1:18443'
WHERE EXISTS (SELECT 1 FROM users)
  AND NOT EXISTS (SELECT 1 FROM settings WHERE key = 'panel.listen');
`,
	// v20：“这台设备”测速记下设备的来源地址，页面用它标出每次是从哪个网络测的、按网络对比。之前的结果没有记，是空的。
	`
ALTER TABLE speedtests ADD COLUMN client_ip TEXT NOT NULL DEFAULT '';
`,
	// v21：证书到期提醒。cert_alerts 是已经发过的提醒（主机、证书、到期时间、档位），面板重启后不重发；已有的通知渠道加上这个新事件。
	`
CREATE TABLE cert_alerts (
	host   TEXT    NOT NULL,
	name   TEXT    NOT NULL,
	expiry TEXT    NOT NULL,
	level  TEXT    NOT NULL,
	ts     INTEGER NOT NULL,
	PRIMARY KEY (host, name, expiry, level)
) WITHOUT ROWID;
UPDATE notify_channels SET body = json_insert(body, '$.events[#]', 'cert.expiring')
WHERE json_type(body, '$.events') = 'array';
`,
	// v22：定时任务。body 是任务的 JSON（时间表、主机、命令、预先批准和最近一次触发）。
	`
CREATE TABLE schedules (
	id   TEXT PRIMARY KEY,
	body TEXT NOT NULL
);
`,
	// v23：哪些主机开了 SSH 短期证书登录。state 是 on 或 leaving（正在停用，等用密钥登录成功才删掉这一行）。
	`
CREATE TABLE ssh_cert_hosts (
	host  TEXT PRIMARY KEY,
	state TEXT NOT NULL,
	at    TEXT NOT NULL,
	who   TEXT NOT NULL
);
`,
	// v24：请求上的来源标记分清应用的哪种操作：“app:”只留给安装，修改设置改成“app-config:”，修改统一登录改成“app-sso:”。
	// 之前这三种都记成“app:”，页面只好再看意图里有没有“安装应用 ”来分辨；把已有的请求按当时的意图改过来。
	`
UPDATE requests SET body = json_set(body, '$.snippet', 'app-config:' || substr(json_extract(body, '$.snippet'), 5))
WHERE json_extract(body, '$.snippet') LIKE 'app:%' AND json_extract(body, '$.intent') LIKE '修改应用实例 %';
UPDATE requests SET body = json_set(body, '$.snippet', 'app-sso:' || substr(json_extract(body, '$.snippet'), 5))
WHERE json_extract(body, '$.snippet') LIKE 'app:%' AND json_extract(body, '$.intent') LIKE '修改统一登录 %';
`,
	// v25：应用健康检查。已有的通知渠道加上“应用不正常”“应用恢复正常”两个新事件。
	`
UPDATE notify_channels SET body = json_insert(json_insert(body, '$.events[#]', 'app.down'), '$.events[#]', 'app.recovered')
WHERE json_type(body, '$.events') = 'array';
`,
	// v26：助手卡片（每台主机上的每种 AI 助手一张：名字、职责、角色、工作目录、长期指示）和主 Agent 的派发记录。body 是带版本号的 JSON。
	`
CREATE TABLE agent_cards (
	host TEXT NOT NULL,
	kind TEXT NOT NULL,
	body TEXT NOT NULL,
	PRIMARY KEY (host, kind)
) WITHOUT ROWID;
CREATE TABLE agent_dispatches (
	id         TEXT PRIMARY KEY,
	created_at TEXT NOT NULL,
	body       TEXT NOT NULL
);
CREATE INDEX agent_dispatches_created ON agent_dispatches (created_at);
`,
	// v27：免打扰时段里攒着的通知，时段过了合成一条摘要发出再删掉。at 是毫秒时间戳，text 已经是渠道的语言。
	`
CREATE TABLE notify_held (
	id       INTEGER PRIMARY KEY AUTOINCREMENT,
	channel  TEXT NOT NULL,
	at       INTEGER NOT NULL,
	severity TEXT NOT NULL,
	text     TEXT NOT NULL
);
CREATE INDEX notify_held_channel ON notify_held (channel, id);
`,
	// v28：维护中的主机，期间不发它的离线、资源、应用、证书、站点通知。until、at 是毫秒时间戳；auto 表示经面板重启时自动设的。
	`
CREATE TABLE host_maintenance (
	host  TEXT PRIMARY KEY,
	until INTEGER NOT NULL,
	at    INTEGER NOT NULL,
	who   TEXT NOT NULL,
	auto  INTEGER NOT NULL DEFAULT 0
);
`,
	// v29：网站检查。表里是关掉了检查的站点；已有的通知渠道加上“网站打不开”“网站恢复正常”两个新事件。
	`
CREATE TABLE site_checks_off (
	host    TEXT NOT NULL,
	address TEXT NOT NULL,
	PRIMARY KEY (host, address)
) WITHOUT ROWID;
UPDATE notify_channels SET body = json_insert(json_insert(body, '$.events[#]', 'site.down'), '$.events[#]', 'site.up')
WHERE json_type(body, '$.events') = 'array';
`,
	// v30：每台主机上登录成功过的来源网段（IPv4 /24、IPv6 /64），用来认出陌生的来源；login_checks 记上次看成是什么时候。
	// 时间都是毫秒时间戳；is_new 表示开始检查以后才第一次出现。已有的通知渠道加上“有人从新地址登录主机”这个新事件。
	`
CREATE TABLE login_sources (
	host       TEXT NOT NULL,
	net        TEXT NOT NULL,
	first_seen INTEGER NOT NULL,
	last_seen  INTEGER NOT NULL,
	is_new     INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (host, net)
) WITHOUT ROWID;
CREATE TABLE login_checks (
	host TEXT PRIMARY KEY,
	at   INTEGER NOT NULL
) WITHOUT ROWID;
UPDATE notify_channels SET body = json_insert(body, '$.events[#]', 'host.login')
WHERE json_type(body, '$.events') = 'array';
`,
	// v31：登录着面板的设备。会话记下登录时的地址和浏览器、最近使用的时间和地址；login_known 是登录过的设备和网段（毫秒时间戳），
	// 用来认出陌生的登录。已有的通知渠道加上“新设备登录面板”这个新事件。
	`
ALTER TABLE sessions ADD COLUMN ip TEXT NOT NULL DEFAULT '';
ALTER TABLE sessions ADD COLUMN ua TEXT NOT NULL DEFAULT '';
ALTER TABLE sessions ADD COLUMN seen_at TEXT NOT NULL DEFAULT '';
ALTER TABLE sessions ADD COLUMN seen_ip TEXT NOT NULL DEFAULT '';
CREATE TABLE login_known (
	user_id    TEXT NOT NULL,
	kind       TEXT NOT NULL,
	value      TEXT NOT NULL,
	first_seen INTEGER NOT NULL,
	last_seen  INTEGER NOT NULL,
	PRIMARY KEY (user_id, kind, value)
) WITHOUT ROWID;
UPDATE notify_channels SET body = json_insert(body, '$.events[#]', 'auth.login')
WHERE json_type(body, '$.events') = 'array';
`,
	// v32：主机的服务商、到期日和费用（所有者填的）。day 是填的到期日是几号，price 是价格乘 100（没填是空）。
	// host_expiry_alerts 是已经发过的到期提醒；已有的通知渠道加上这个新事件。
	`
CREATE TABLE host_billing (
	host     TEXT PRIMARY KEY,
	provider TEXT    NOT NULL,
	expires  TEXT    NOT NULL,
	day      INTEGER NOT NULL,
	cycle    TEXT    NOT NULL,
	price    INTEGER,
	currency TEXT    NOT NULL,
	note     TEXT    NOT NULL,
	url      TEXT    NOT NULL
);
CREATE TABLE host_expiry_alerts (
	host    TEXT    NOT NULL,
	expires TEXT    NOT NULL,
	level   TEXT    NOT NULL,
	ts      INTEGER NOT NULL,
	PRIMARY KEY (host, expires, level)
) WITHOUT ROWID;
UPDATE notify_channels SET body = json_insert(body, '$.events[#]', 'host.expiring')
WHERE json_type(body, '$.events') = 'array';
`,
	// v33：应用的定时备份没有按时做成时提醒。backup_alerts 是已经提醒过、还没恢复的定时任务，面板重启后不重发；已有的通知渠道加上这个新事件。
	`
CREATE TABLE backup_alerts (
	id TEXT    PRIMARY KEY,
	ts INTEGER NOT NULL
) WITHOUT ROWID;
UPDATE notify_channels SET body = json_insert(body, '$.events[#]', 'backup.stale')
WHERE json_type(body, '$.events') = 'array';
`,
	// v34：面板自动备份自己失败时提醒。已有的通知渠道加上这个新事件。
	`
UPDATE notify_channels SET body = json_insert(body, '$.events[#]', 'system.backup')
WHERE json_type(body, '$.events') = 'array';
`,
	// v35：定时任务的执行记录（每个任务只留最近的若干条，给页面显示用）。已有的请求里属于定时任务的，每个任务取最近 20 条带过来。
	`
CREATE TABLE schedule_runs (
	id       INTEGER PRIMARY KEY AUTOINCREMENT,
	schedule TEXT    NOT NULL,
	at       TEXT    NOT NULL,
	state    TEXT    NOT NULL,
	request  TEXT    UNIQUE,
	manual   INTEGER NOT NULL DEFAULT 0,
	ms       INTEGER NOT NULL DEFAULT 0,
	reason   TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX schedule_runs_schedule ON schedule_runs (schedule, id);
INSERT INTO schedule_runs (schedule, at, state, request)
SELECT sid, created_at, state, id FROM (
	SELECT *, ROW_NUMBER() OVER (PARTITION BY sid ORDER BY created_at DESC) AS n FROM (
		SELECT id, created_at, state, CASE WHEN json_valid(body) THEN json_extract(body, '$.schedule') END AS sid FROM requests
	) WHERE sid IN (SELECT id FROM schedules)
) WHERE n <= 20 ORDER BY created_at;
`,
	// v36：网页上和助手的会话。brief 是列表要用的那部分，open 表示还有没回复完的；updated_at 是毫秒时间戳。
	`
CREATE TABLE agent_chats (
	id         TEXT PRIMARY KEY,
	user       TEXT    NOT NULL,
	updated_at INTEGER NOT NULL,
	open       INTEGER NOT NULL DEFAULT 0,
	brief      TEXT    NOT NULL,
	body       TEXT    NOT NULL
);
CREATE INDEX agent_chats_user ON agent_chats (user, updated_at);
`,
	// v37：每个助手现在能用的模型和思考强度（上一次从它那里读到的）。request 是最近一次去读的请求，error 是它没读成的原因；at 是毫秒时间戳。
	`
CREATE TABLE agent_models (
	host      TEXT    NOT NULL,
	kind      TEXT    NOT NULL,
	container TEXT    NOT NULL DEFAULT '',
	request   TEXT    NOT NULL DEFAULT '',
	error     TEXT    NOT NULL DEFAULT '',
	at        INTEGER NOT NULL DEFAULT 0,
	body      TEXT    NOT NULL DEFAULT '',
	PRIMARY KEY (host, kind, container)
);
`,
	// v38：令牌分用途：mcp 连 /mcp，chat 连会话入口 /chatlink。放在同一张表里，名称才不会重复（按助手设的档位按名称认）。
	`
ALTER TABLE mcp_tokens ADD COLUMN scope TEXT NOT NULL DEFAULT 'mcp';
`,
	// v39：同一台主机上的同一种助手可以有几张卡片：Hermes 里可以建多个智能体，用 profile 区分（空的是它本身）。
	`
CREATE TABLE agent_cards_next (
	host TEXT NOT NULL,
	kind TEXT NOT NULL,
	profile TEXT NOT NULL DEFAULT '',
	body TEXT NOT NULL,
	PRIMARY KEY (host, kind, profile)
) WITHOUT ROWID;
INSERT INTO agent_cards_next (host, kind, body) SELECT host, kind, body FROM agent_cards;
DROP TABLE agent_cards;
ALTER TABLE agent_cards_next RENAME TO agent_cards;
`,
	// v40：会话列表要显示最后一句：有回复就是回复的开头，没有就是发出去的那句。
	`
UPDATE agent_chats SET brief = json_set(brief, '$.last', substr(COALESCE(
	(SELECT json_extract(r.value, '$.text') FROM json_each(body, '$.turns[#-1].replies') r
		WHERE json_extract(r.value, '$.state') = 'ok' AND json_extract(r.value, '$.text') <> '' LIMIT 1),
	json_extract(body, '$.turns[#-1].text'), ''), 1, 200))
WHERE json_valid(brief) AND json_valid(body);
`,
	// v41：智能体的定时工作：哪个定时任务是哪个智能体的、让它做什么、结果放进谁的哪个会话。时间和命令在 schedules 里。
	`
CREATE TABLE bot_tasks (
	schedule TEXT PRIMARY KEY,
	user TEXT NOT NULL,
	host TEXT NOT NULL,
	profile TEXT NOT NULL,
	task TEXT NOT NULL,
	chat TEXT NOT NULL DEFAULT ''
) WITHOUT ROWID;
`,
	// v42：给群起的名字。几个助手一起聊过就是一个群，members 是成员的编号排好序用 + 连起来。
	`
CREATE TABLE chat_groups (
	user TEXT NOT NULL,
	members TEXT NOT NULL,
	name TEXT NOT NULL,
	PRIMARY KEY (user, members)
) WITHOUT ROWID;
`,
	// v43：审计页要数出“关键操作”有多少条，记录多了以后不能每次都把每条的内容读出来解析。
	// 三个表达式和 audit.Filter 拼查询条件时写的一字不差，否则用不上。索引不改记录，哈希链和触发器都不变。
	// 先看是不是合法的 JSON：库被外面改坏一条的时候，更要能升级、能打开面板去校验。
	`
CREATE INDEX audit_kind ON audit (CASE WHEN json_valid(body) THEN json_extract(body, '$.type') ELSE '' END, CASE WHEN json_valid(body) THEN json_extract(body, '$.detail.denied') END, CASE WHEN json_valid(body) THEN json_extract(body, '$.detail.tool') END);
`,
	// v44：主机的别名：给外面看的名字（所有者填的）。host 是真名，别的地方一律还用它。
	`
CREATE TABLE host_aliases (
	host       TEXT PRIMARY KEY,
	alias      TEXT NOT NULL,
	updated_at TEXT NOT NULL
) WITHOUT ROWID;
`,
}

// SchemaVersion 是当前代码认识的结构版本。
func SchemaVersion() int { return len(migrations) }

// Open 打开（必要时创建）数据目录里的数据库，并迁移到当前结构。迁移已有的数据之前先留一份快照。
func Open(dataDir string) (*sql.DB, error) {
	if err := checkDatabasePath(dataDir); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, err
	}
	db, err := open(dataDir)
	if err != nil {
		return nil, err
	}
	if err := migrate(db, dataDir); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// 过去直接拼接 file:，特殊字符可能让 SQLite 把数据库放在数据目录外。
// 新路径下没有库时先检查旧位置。不同目录可能指向同一旧文件，不能擅自搬动或复用。
func checkDatabasePath(dir string) error {
	if !strings.ContainsAny(dir, "?#%") {
		return nil
	}
	path := filepath.Join(dir, dbName)
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	old, _, _ := strings.Cut(path, "?")
	old, _, _ = strings.Cut(old, "#")
	// SQLite 按字节解码，孤立的 % 不影响其他转义，%00 结束路径。
	old = regexp.MustCompile(`%[0-9A-Fa-f]{2}`).ReplaceAllStringFunc(old, func(s string) string {
		part, _ := url.PathUnescape(s)
		return part
	})
	old, _, _ = strings.Cut(old, "\x00")
	if old == path {
		return nil
	}
	for _, p := range []string{old, filepath.Join(dir, "master_key"), filepath.Join(dir, "audit.jsonl")} {
		if p == "" {
			continue
		}
		if info, err := os.Stat(p); err == nil {
			if !info.IsDir() {
				return errors.New("数据目录名含有 SQLite 地址特殊字符，发现旧数据但目录里没有 hostower.db。已停止建库，请停机核对原数据库、日志和主密钥，完整备份后恢复到不含 ?、# 和 % 的普通路径")
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// 避免目录名里的 ?、# 或 % 被解释为连接参数。
func sqliteURI(path string) string {
	return "file:" + (&url.URL{Path: filepath.ToSlash(path)}).EscapedPath()
}

// SQLiteVersion 报告实际链接的引擎版本，不访问用户的数据目录。
func SQLiteVersion() (string, error) {
	db, err := sql.Open(sqliteDriver, ":memory:")
	if err != nil {
		return "", err
	}
	defer db.Close()
	var v string
	err = db.QueryRow("SELECT sqlite_version()").Scan(&v)
	return v, err
}

func open(dataDir string) (*sql.DB, error) {
	db, err := sql.Open(sqliteDriver, sqliteURI(filepath.Join(dataDir, dbName))+"?"+sqliteOptions)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // 单写者；单节点足够
	return db, nil
}

// NewerError 表示数据库的结构比这个程序认识的新：它被更新的版本升级过。
type NewerError struct{ Have, Know int }

func (e *NewerError) Error() string {
	return fmt.Sprintf("数据库的结构版本是 %d，这个版本只认识到 %d：它被更新的版本升级过。"+
		"请换回更新的版本；要留在这个版本，先停掉面板，运行 hostower rollback 换回升级前自动留的数据库快照", e.Have, e.Know)
}

func migrate(db *sql.DB, dataDir string) error {
	var have int
	if err := db.QueryRow("PRAGMA user_version").Scan(&have); err != nil {
		return err
	}
	if have > len(migrations) {
		return &NewerError{Have: have, Know: len(migrations)}
	}
	if have > 0 && have < len(migrations) {
		if err := takeSnapshot(db, dataDir, have); err != nil {
			return fmt.Errorf("升级数据库之前留快照失败，没有升级（数据目录所在的磁盘是不是满了？）：%w", err)
		}
	}
	for v := have; v < len(migrations); v++ {
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(migrations[v]); err != nil {
			tx.Rollback()
			return fmt.Errorf("迁移到结构版本 %d 失败：%w", v+1, err)
		}
		if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", v+1)); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}
