// API 层：类型定义和请求封装。写请求带自定义头，配合服务端的来源校验。
import { t, ts } from "./i18n";

export type Level = "L0" | "L1" | "L2" | "L3";

export interface Finding { command: string; level: Level; rule: string; reason: string }

export interface Sample { ts: number; cpu: number; mem: number; disk: number; load: number; swap: number; rx: number; tx: number; cache: number; load5: number; load15: number; dr: number; dw: number; temp: number }
export interface DiskInfo { mount: string; device: string; totalKB: number; used: number }
export interface ContainerStat { name: string; cpu: number; memBytes: number; mem: number; netRx: number; netTx: number; history?: number[] }

export interface ProcStat { pid: number; name: string; cpu: number; memBytes: number }
export interface HostStatus {
  host: string; online: boolean; known: boolean; error?: string; lastSeen?: number;
  os?: string; kernel?: string; ncpu?: number; memKB?: number; diskKB?: number; uptimeSec?: number; swapKB?: number; procs?: number; disks?: DiskInfo[]; containers?: ContainerStat[];
  /** 主机上增强采集程序的版本；没有表示用的是内置脚本。 */
  agent?: string; topProcs?: ProcStat[];
  /** CPU 型号、整机型号、磁盘：连上主机后才有，每 6 小时更新。 */
  hardware?: Hardware;
  /** 本周期的流量用量；没有设流量配额时没有。 */
  quota?: QuotaStatus;
  /** 别名，和 Host.alias 是同一个：跟着状态一起推过来。 */
  alias?: string;
  latest?: Sample; history?: Sample[];
}

export interface Hardware {
  arch?: string; cpuVendor?: string; cpuModel?: string; sockets?: number; cores?: number; threads?: number; maxMHz?: number; l3?: string;
  hypervisor?: string; virtual?: boolean; vendor?: string; product?: string; board?: string;
  disks?: { name: string; bytes: number; kind?: "ssd" | "hdd"; model?: string }[];
  at: number;
}

export interface Host {
  name: string; addr: string; executor: string; credential?: string; tags: string[];
  sensitivity: "low" | "normal" | "high"; source: "file" | "managed" | "builtin"; status: HostStatus;
  /** 对外显示的名字；没设过就没有。地址、接口、命令里一律用 name。 */
  alias?: string;
  /** 实际生效的告警线。 */
  lines?: AlertLines;
  /** 有值表示正在维护：到 until 为止不发它的离线、资源、应用、证书、站点通知。auto 是经面板重启时自动设的。 */
  maintenance?: Maintenance;
  /** 服务商、到期日和费用；没填过（或不是所有者）就没有。 */
  billing?: Billing;
}

/** days 是离到期还有几天（过期是负数）；soon 是该提醒了。 */
export interface Billing {
  provider: string; expires: string; cycle: "month" | "quarter" | "half" | "year" | "none"; price: string; currency: string; note: string; url: string;
  days?: number; soon?: boolean;
}

export interface Group { name: string; selector?: string; hosts?: string[]; members: string[] }

export interface Target {
  host: string; sensitivity: string; command: string; level: Level; findings: Finding[];
  state: "waiting" | "running" | "ok" | "failed" | "error" | "skipped";
  exitCode?: number; error?: string; output: string; outputBytes: number; truncated?: boolean;
  startedAt?: string; endedAt?: string; auditSeq?: number; backup?: string;
  /** 下面这些只有分步请求（kind 是 plan）才有：targets 就是按顺序排好的步骤，同一台主机可以出现多次。 */
  step?: number; title?: string; undo?: string; undoState?: "running" | "ok" | "failed" | "error"; undoOutput?: string; undoError?: string;
  timeoutSec?: number; stdinFrom?: number; input?: { kind: string; label: string; env?: { env: string; ref: string }[] };
}

/** 一步（或一台主机）在页面上的标识：分步请求按第几步，别的按主机名。输出也按它分开存。 */
export const targetKey = (t: { host: string; step?: number }) => (t.step ? t.host + "#" + t.step : t.host);

export type ReqState = "pending" | "running" | "done" | "failed" | "denied" | "rejected" | "expired" | "cancelled" | "interrupted";

export interface Actor { id: string; name: string; kind: string; entry: string }

/** 一台主机上 Docker 的情况（只读检查的结果）。 */
export type HostMaintAction = "upgrade" | "reboot" | "fix-hostname";
export interface HostMaint {
  user: string; root: boolean; sudo: boolean; docker: boolean; inGroup: boolean; hostname: string; resolves: boolean;
  reboot: boolean; rebootPkgs?: string[]; pm?: "apt" | "dnf"; lists?: number; upgrades: { name: string; version?: string; security?: boolean }[]; security: number;
}
export type HostServiceAction = "start" | "stop" | "restart" | "enable" | "disable";
export interface HostService {
  unit: string; description?: string; state: "failed" | "restarting" | "running" | "starting" | "stopping" | "exited" | "stopped";
  boot: "on" | "off" | "static" | "masked"; by?: string; memory?: number; since?: number;
  /** 停掉它会有特别后果的分类（见 internal/hostsvc 的 Guard）。 */
  guard?: "panel" | "ssh" | "network" | "tunnel" | "firewall" | "docker" | "base" | "proxy";
}
export interface HostServiceDetail extends HostService { pid?: number; cpuSec?: number; tasks?: number; restarts?: number; exitCode?: number; result?: string; path?: string; logs: string }
export interface HostServices { list: { user: string; root: boolean; sudo: boolean; systemd: boolean; init?: string; services: HostService[] }; panelInDocker: boolean }
/** 一个目录里每个子目录占多少。pending：限定的时间里没算到；mount：另一个文件系统，没算进来。 */
export interface DiskUsage { path: string; root: boolean; sudo: boolean; missing?: boolean; totalKB: number; filesKB: number; dirs: { name: string; kb: number; pending?: boolean; mount?: boolean }[]; more?: number; partial?: boolean; denied?: boolean }
export interface DiskFiles { files: { path: string; bytes: number; mtime: number }[]; partial?: boolean; denied?: boolean }
export interface DiskCleanItem { key: "apt" | "dnf" | "journal" | "tmp" | "images" | "build"; bytes: number; count?: number }
export interface DiskClean { user: string; root: boolean; sudo: boolean; items: DiskCleanItem[]; unused?: number }
export interface DockerStatus { docker: boolean; compose: boolean; root: boolean; sudo: boolean; user?: string; inGroup: boolean; distro?: string; os?: string }

/** 主机的档位：AI 发起的请求按它放行。 */
export type Tier = "ask" | "auto" | "full";
export interface TierSetting { tier: Tier; by?: string; at?: string }
/** source：host 单独设的 | default 跟随默认 | local 面板所在的主机，没单独设过时固定按审批。 */
export interface HostTier extends TierSetting { source: "agent-host" | "agent" | "host" | "default" | "local"; agent?: string }
/** 一个助手（MCP 令牌，chat 是会话令牌）的默认和它在每台主机上实际生效的档位。签发给智能体的带它的名字和头像。 */
export interface AgentTierRow { name: string; bot?: string; face?: string; chat?: boolean; default?: TierSetting; hosts: Record<string, HostTier> }
export interface AgentTierChange { agent: string; host?: string; tier: Tier | "" }
/** 助手卡片：一台主机上的一种 AI 编程助手，主 Agent 只能把任务交给有卡片的助手。 */
export type CrewRole = "general" | "dev" | "review" | "qa";
/** container 非空表示容器版（这台主机上的实例名）：任务在容器里运行，不用工作目录。 */
export interface AgentCard { host: string; kind: string; name: string; duty?: string; role: CrewRole; dir: string; container?: string; notes?: string; by?: string; at?: string }
export interface CrewDispatch { id: string; main: string; host: string; kind: string; card: string; task: string; write: boolean; requestId: string; at: string; state?: ReqState; level?: Level; policy?: boolean; profile?: string }
/** 智能体：住在一个容器版 Hermes 里，有自己的设定、记忆和会话（见 internal/gateway/bots.go）。profile 是它在 Hermes 里的编号；
 * job 是正在进行的、或者没做成的一次新建、修改、删除；ready 是已经建好、能聊天。 */
export interface BotCard extends AgentCard, ChatTune {
  profile: string; container: string; face: string; persona?: string; ready?: boolean;
  /** 在面板上给它选的备用模型；wrote 是上一次写进 Hermes 的时间，job.backup 是有一次还没写进去。 */
  fallback?: BotFallback; wrote?: string;
  job?: { op: "create" | "update" | "delete"; request: string; state: "pending" | "running" | "denied" | "failed"; error?: string; backup?: boolean };
}
/** 一个模型：哪个供应商的哪一个。 */
export interface ModelRef { provider: string; model: string }
/** 读到的一个备用模型：url 是写了自己的接口地址（和默认模型用的不是同一个），count 是同一个模型设了几个地址。 */
export interface BackupRef extends ModelRef { url?: boolean; count?: number }
/** 读到的一份备用模型：odd 是另外有几个名字特殊、面板上改不了的；late 是智能体那里还是 Hermes 以前的那一份。 */
export interface BackupChain { list: BackupRef[]; odd?: number; late?: boolean }
/** 智能体的备用模型：跟着 Hermes、自己选几个（list，按顺序试）、不用备用。 */
export interface BotFallback { mode: "follow" | "own" | "off"; list?: ModelRef[] }
/** main：建好以后当主 Agent，只在新建时有用。fallback 不带就是不改。 */
export interface BotBody extends ChatTune { name: string; duty: string; persona: string; face: string; main?: boolean; fallback?: BotFallback }
/** 正在接成主 Agent 的智能体，或者上次没接成的那个。 */
export interface CrewNext { host: string; kind: string; profile: string; request: string; state: "pending" | "running" | "denied" | "failed"; error?: string; at: string }
export interface CrewInfo { cards: AgentCard[]; bots: BotCard[]; main: { name: string; host?: string; kind?: string; profile?: string; by: string; at: string } | null; next?: CrewNext; tokens: string[]; botTokens?: Record<string, string>; dispatches: CrewDispatch[]; limits: { active: number; perHour: number } }
export interface TierInfo { default: TierSetting; hosts: (HostTier & { name: string })[]; agentAuto: { on: boolean; by?: string; at?: string }; agents: AgentTierRow[] }

/** 和助手的会话（见 internal/gateway/agentchat.go）。 */
/** 智能体带 profile、名字和头像；其他助手没有。 */
export interface ChatPeer { host: string; kind: string; dir?: string; container?: string; profile?: string; name?: string; face?: string }
/** state：等批准 pending、在跑 running，结束后是 ok / failed / error / skipped，或者请求自己的结果；lost 是找不到记录了。name、face 由页面按智能体补上。 */
export interface ChatReply { host: string; kind: string; profile?: string; name?: string; face?: string; request: string; state: string; text?: string; start?: string; end?: string; files?: string[]; think?: boolean; tools?: number; asked?: string[]; switch?: ModelSwitch }
/** 选定的模型 from 没用上，换成备用的 model 答的；两个可能同名、供应商不同。why 是原因：limit 限流或额度用完、busy 出错或过载、login 登录或 Key 用不了、missing 没有这个模型、net 连不上；不知道就没有。 */
export interface ModelSwitch { from: string; fromProvider?: string; model: string; provider?: string; why?: string }
/** 助手做的一步。act 是归好类的动作（run、read、edit…），认不出的没有，显示 tool（它自己的名字）。
 * act 是 ask 时是智能体去问了队友：tool 是队友的编号，who、face 是它的名字和头像，title 是问的话，output 是回答。 */
export interface AgentStep { kind: "think" | "say" | "tool"; text?: string; act?: string; tool?: string; title?: string; args?: string; output?: string; ms?: number; state?: "running" | "failed"; who?: string; face?: string }
export interface AgentRun { kind: string; answer: string; steps: AgentStep[]; tools: number; think: boolean; cut?: boolean; asked?: string[]; switch?: ModelSwitch }
/** 用哪个模型、想多深；空表示跟随助手自己的设置。 */
/** 这一条用的模型和思考强度；provider 只有同时登录几家供应商的 Hermes 才带。 */
export interface ChatTune { model?: string; effort?: string; provider?: string }
/** 一个助手现在能用的模型。efforts 是这个模型认的思考强度：空的是调不了，null 是它没报出来。open 表示清单来自公开目录，模型名可以自己输。
 * fallback 是 Hermes 自己的备用模型，没读出来就没有；bots 是它的智能体现在各自的（按编号）。 */
export interface AgentCaps {
  open?: boolean; login?: "in" | "out"; account?: string; provider?: string; model?: string; follow: string[];
  fallback?: BackupChain; bots?: Record<string, BackupChain>;
  providers: { id: string; name: string; expired?: boolean; auth?: "key" | "login" | "own" | "free"; models: { id: string; name?: string; efforts: string[] | null }[] }[];
}
/** request 是正在读取的请求；efforts 是这种助手的命令行认的全部档位。 */
export interface AgentModels { caps: AgentCaps | null; at?: string; request: string; state: string; error: string; efforts: string[] }
/** via 是从哪个接入的应用发的（会话令牌的名称），在网页上发的没有；to 是群聊里点了名的那几个；auto 是定时工作到点自动发的。 */
export interface ChatTurn extends ChatTune { via?: string; to?: string[]; auto?: boolean; proactive?: boolean; at: string; text: string; write?: boolean; summary?: boolean; replies: ChatReply[] }
export interface AgentChat { id: string; title: string; lead?: boolean; peers: ChatPeer[]; at: string; turns: ChatTurn[] }
/** last 是最后一句：有回复就是回复的开头。 */
export interface ChatBrief { id: string; title: string; lead?: boolean; peers: ChatPeer[]; at: string; open: string[]; bad?: boolean; last: string }
/** 搜到的一个会话：turn 是最近一处在第几条（-1 是只有标题里有），who 是谁说的（空是自己），n 是一共几处。 */
export interface ChatHit extends ChatBrief { turn: number; who: string; text: string; n: number }
/** 资料库里的一个文件：谁在哪个会话的第几条里交出来的。 */
export interface ChatMade { chat: string; title: string; turn: number; at: string; host: string; kind: string; profile?: string; path: string }
/** 智能体的一件定时工作：底下是一个定时任务，task 是让它做的事，chat 是结果放在哪个会话。 */
export interface BotTask extends ScheduleItem { task: string; chat?: string }
/** chat 为空是新开一个会话，要带 peers；summary 是让哪个助手（主机/种类）汇总上一条里各个助手的回复；to 是群聊里只问哪几个。 */
export interface ChatSend extends ChatTune { chat?: string; peers?: ChatPeer[]; text: string; write?: boolean; summary?: string; to?: string[] }

export interface Req {
  id: string; kind: "command" | "file.write" | "terminal" | "plan"; intent: string; actor: Actor; snippet?: string;
  level: Level; digest: string; confirm?: string;
  strategy: { concurrency: number; canary: boolean; stopOnError: boolean };
  targets: Target[];
  file?: { path: string; content?: string; old?: string; oldExists: boolean };
  input?: { kind: "secret" | "upload" | "envfile"; label: string; size?: number; sha256?: string; env?: { env: string; ref: string }[] };
  /** 新主机接入请求：执行时用所有者当场填的一次性凭据（只有类型，没有内容）。 */
  oneTime?: "password" | "key";
  terminal?: { attachedAt: string; closedAt?: string; bytes: number; recording: string; truncated?: boolean };
  state: ReqState; createdAt: string; expiresAt?: string; decidedAt?: string; finishedAt?: string;
  /** policy/tiers 非空表示按主机的档位放行（by 是“策略批准”）。 */
  approvals?: { by: string; at: string; reauth: boolean; devBypass?: boolean; policy?: string; tiers?: Record<string, HostTier>; prior?: ScheduleApproval }[];
  /** 非空表示这个请求是哪个定时任务触发的。 */
  schedule?: string;
  deniedBy?: string; denyReason?: string; auditSeq?: number;
}

export interface Preview { level: Level; targets: { host: string; command: string; level: Level; findings: Finding[] }[] }

export interface SnippetParam {
  name: string; type: "string" | "int" | "bool" | "enum" | "path"; title?: string; description?: string;
  required: boolean; default?: unknown; values?: string[]; pattern?: string; min?: number; max?: number;
}

export interface Snippet {
  name: string; title: string; description?: string; version: string; level: Level; selector?: string;
  params: SnippetParam[] | null; command: string; strategy: { concurrency: number; canary: boolean; stopOnError: boolean };
  source?: "file" | "managed"; yaml?: string;
}

export interface AuditBody {
  type: string; actor?: string; actorKind?: string; entry?: string; requestId?: string; parent?: number;
  host?: string; intent?: string; command?: string; level?: Level; reasons?: string[]; approver?: string;
  exitCode?: number; output?: string; backup?: string; snippet?: string; message?: string; detail?: Record<string, unknown>;
}

export interface AuditRecord { seq: number; ts: string; version: number; prevHash: string; hash: string; body: AuditBody }

export interface VerifyResult {
  /** 已经归档、不在数据库里的记录到第几条为止。 */
  archived?: number; ok: boolean; count: number; head: string; brokenAt?: number; message?: string }

export interface User { id: string; name: string; role: string }

export type LoginMethod = "passkey" | "password" | "oidc";
export type VerifyMethod = "passkey" | "totp" | "password";

export interface Bootstrap {
  version: string; dev: boolean; setupRequired: boolean; user: User | null; devSession?: boolean; paused?: boolean; started: number;
  /** 这次会话是怎么登录的。 */
  login?: "passkey" | "password" | "password+totp" | "oidc" | "dev";
  /** 登录页能用的方式和默认显示哪一种。 */
  auth: { methods: LoginMethod[]; default: LoginMethod | "" };
  /** 还在用首次启动生成的初始密码。 */
  initialPassword?: boolean;
  /** 构建封签：signed 发布签名校验通过；unsealed / nokey 自己编译的；invalid 文件被改过。 */
  build?: { status: "signed" | "unsealed" | "invalid" | "nokey"; fingerprint?: string };
  license?: string;
  /** 源代码仓库地址（AGPL：通过网络提供服务时要告诉用户去哪里拿源代码）。 */
  source?: string;
  /** 已经设置了 Passkey 或动态码。 */
  secondFactor?: boolean;
  /** 当前访问地址能不能用 Passkey（浏览器只允许在域名上用；IP 访问时为 false）。 */
  passkey?: boolean;
  /** 所有者还在用默认用户名 admin。 */
  defaultUsername?: boolean;
  /** 启用了 OIDC 登录时有：登录按钮上的名字。 */
  oidc?: { name: string };
}

export interface FileEntry { name: string; size: number; mode: string; modTime: string; dir: boolean; link: boolean }

export class ApiError extends Error {
  status: number;
  /** 服务端返回的中文原文（未翻译），用来判断是哪一种错误。 */
  raw: string;
  constructor(status: number, message: string, raw = "") {
    super(message);
    this.status = status;
    this.raw = raw;
  }
}

export interface Methods { passkey: boolean; password: boolean; defaultLogin: LoginMethod | ""; defaultVerify: VerifyMethod | "" }
/** 一个登录着面板的会话。时间是毫秒时间戳；升级前就登录着、还没再用过的没有来源（ip、ua 是空，seenAt 是 0）。 */
export interface PanelSession {
  id: string; device: string; ua: string; ip: string; seenIp: string; method: string;
  createdAt: number; seenAt: number; expiresAt: number; current: boolean;
}
export interface AuthFactors {
  passkeys: { id: number; name: string; createdAt: string }[];
  factors: { passkeys: number; totp: boolean; password: boolean; passwordInitial: boolean };
  methods: Methods; oidc: boolean;
  /** 能用来验证身份的方式；strong 是能批 L2 的那几种。 */
  verify: VerifyMethod[]; strong: VerifyMethod[]; defaultVerify: VerifyMethod | "";
  verified: boolean; verifiedUntil?: number;
}

async function call<T>(method: string, path: string, body?: unknown, raw?: boolean): Promise<T> {
  const headers: Record<string, string> = {};
  if (method !== "GET") headers["X-Hostower"] = "1";
  if (body !== undefined) headers["Content-Type"] = "application/json";
  const send = () => fetch("/api/v1" + path, {
    method, headers, credentials: "same-origin",
    body: body === undefined ? undefined : raw ? (body as string) : JSON.stringify(body),
  });
  let res: Response;
  try {
    res = await send();
  } catch {
    // 页面放久了，浏览器连接池里的几条空闲连接可能都已经被网络中间设备悄悄断掉，每用到一条就失败一次；
    // 电脑刚唤醒时网络也要过一会儿才通。只读请求隔一会儿再试，最多三次。会改东西的请求不自动重试，免得重复执行。
    if (method !== "GET") throw new ApiError(0, t("无法连接塔台"));
    let ok: Response | undefined;
    for (const wait of [300, 1000, 2500]) {
      await new Promise((r) => setTimeout(r, wait));
      try { ok = await send(); break; } catch { /* 再试 */ }
    }
    if (!ok) throw new ApiError(0, t("无法连接塔台"));
    res = ok;
  }
  const text = await res.text();
  let data: unknown = null;
  try { data = text ? JSON.parse(text) : null; } catch { /* 非 JSON 响应 */ }
  if (!res.ok) {
    // 服务端的错误提示是中文原文，在这里统一翻译成界面语言。
    const raw = (data as { error?: string } | null)?.error;
    const msg = raw ? ts(raw) : t("请求失败（{status}）", { status: res.status });
    if (res.status === 401 && !path.startsWith("/auth")) {
      window.dispatchEvent(new Event("hostower:unauthorized"));
    }
    throw new ApiError(res.status, msg, raw ?? "");
  }
  return data as T;
}

const q = (params: Record<string, string | number | undefined>) => {
  const sp = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) if (v !== undefined && v !== "") sp.set(k, String(v));
  const s = sp.toString();
  return s ? "?" + s : "";
};

type Ceremony = { ceremony: string; options: { publicKey: unknown } };

export interface SubmitBody {
  command?: string; snippet?: string; params?: Record<string, unknown>;
  selector?: string; hosts?: string[]; intent?: string; draft?: Snippet;
  strategy?: { concurrency: number; canary: boolean; stopOnError: boolean };
}

/** 一个容器的镜像在仓库里的新情况：新构建、固定版本标签的新版本、上游的新大版本。 */
export interface ImageNews { image: string; rebuilt?: boolean; upstream?: string; newer?: string; newerImage?: string }
export interface Container { ID: string; Image: string; Names: string; Ports: string; State: string; Status: string; CreatedAt?: string; Labels?: string }
export interface Image { ID: string; Repository: string; Tag: string; Size: string; CreatedSince: string }
export interface Registry { name: string; server?: string; username?: string; updatedAt: string }
export interface DeployBody { name: string; image: string; ports: string[]; env: string[]; volumes: string[]; restart: string; replace: boolean; secrets: { env: string; secret: string }[]; removeOld?: string }
export interface NotifyChannel {
  id: string; name: string; kind: "webpush" | "telegram" | "feishu" | "discord" | "email"; enabled: boolean; lang: string; // 语言代码，见 locales/languages.json
  events: string[]; hosts?: string[]; hasSecret: boolean;
  telegram?: { chatId: string };
  email?: { host: string; port: number; security: "tls" | "starttls" | "none"; username?: string; from: string; to: string[] };
  webpush?: { sub: string; service: string }; // sub 是推送地址的指纹，用来认出“这台设备”
  quiet?: { from: string; to: string; tz: string }; // 免打扰时段，时间是 HH:MM，按 tz 算，可以跨零点
}
export interface NotifySecret { token?: string; webhook?: string; sign?: string; password?: string; endpoint?: string; p256dh?: string; auth?: string }
export interface NotifyStatus { lastOk?: number; lastError?: string; lastErrorAt?: number; sent: number; dropped: number; held?: number }
export interface NotifyEvent { key: string; group: string; default: boolean }
export interface Maintenance { until: number; at: number; by: string; auto?: boolean }
/** 告警线：使用率超过 over（百分比）、持续 minutes 分钟才通知；off 是这台主机上不看这一项。 */
export type AlertKind = "disk" | "memory" | "cpu";
export interface AlertLine { off?: boolean; over?: number; minutes?: number }
export type AlertLines = Partial<Record<AlertKind, AlertLine>>;
export interface AlertLinesConfig { default: AlertLines; hosts: Record<string, AlertLines> }
export interface UpdateStatus {
  supported: boolean; reason?: string; current: string; auto: boolean; latest?: string; url?: string; newer: boolean;
  checkedAt?: number; state: "idle" | "checking" | "downloading" | "restarting"; error?: string;
  /** 上一次切换过去却没能启动的版本；restored 是一起换回的数据库快照。 */
  failed?: { version: string; at: number; restored?: string };
}
export interface ContainerDetail {
  id: string; name: string; image: string; imageId: string; created: string; status: string; health?: string;
  startedAt?: string; finishedAt?: string; exitCode: number; oomKilled: boolean; restartCount: number; restart: string;
  command: string[]; workDir?: string; user?: string; privileged: boolean; networkMode?: string; memoryLimit: number; cpuLimit: number;
  project?: string; service?: string; labels: number; app?: string;
  ports: { container: string; proto: string; hostIp?: string; hostPort?: string }[];
  mounts: { type: string; source: string; destination: string; readOnly: boolean }[];
  env: { key: string; value: string; masked: boolean; fromImage: boolean }[];
  networks: { name: string; ip?: string; aliases?: string[] }[];
}
export interface ContainerAction { host: string; action: string; name?: string; image?: string; images?: string[]; volumes?: string[]; registry?: string; upload?: string; deploy?: DeployBody }
/** 数据卷。app：installed 是还装着的应用的，removed 是应用卸载后留下的；project 是 Compose 项目（应用的实例名）。 */
export interface Volume { name: string; anonymous?: boolean; driver: string; device?: string; created?: number; project?: string; app?: "installed" | "removed"; usedBy: { name: string; running: boolean }[] }
export interface UploadInfo { id: string; name: string; size: number; sha256: string }
export interface PanelField { key: string; env: string; stored: string; effective: string; fromEnv: boolean }
export interface PanelView {
  fields: PanelField[]; restartNeeded: boolean; certError?: string;
  cert?: { subject: string; names: string[] | null; issuer: string; notAfter: string; daysLeft: number };
}

export interface SelfSample { ts: number; cpu: number; mem: number; load: number; rx: number; tx: number }
export interface SelfStatus {
  hostname: string; os: string; arch: string; ncpu: number; system: boolean; memBytes: number;
  /** Hostower 自己跑在容器里：网络只算这个容器，系统名是镜像的，磁盘是数据卷。 */
  container?: boolean;
  diskPath: string; diskTotal: number; diskUsed: number; latest?: SelfSample; history: SelfSample[];
  procBytes: number; goroutines: number; dbBytes: number; goVersion: string;
}

export interface OneTimeLogin { user: string; password?: string; privateKey?: string; passphrase?: string }

export interface HostBody { name: string; addr: string; executor: string; credential: string; tags: string[]; sensitivity: string }

const botPath = (host: string, profile: string) => `/crew/bots/${encodeURIComponent(host)}/${encodeURIComponent(profile)}`;

export const api = {
  bootstrap: () => call<Bootstrap>("GET", "/bootstrap"),
  hosts: () => call<{ hosts: Host[]; groups: Group[] }>("GET", "/hosts"),
  openTerminal: (host: string) => call<Req>("POST", "/terminal", { host }),
  hostMetrics: (name: string, range: string) => call<{ samples: Sample[] }>("GET", `/hosts/${encodeURIComponent(name)}/metrics` + q({ range })),
  hostTraffic: (name: string) => call<TrafficView>("GET", `/hosts/${encodeURIComponent(name)}/traffic`),
  setHostTraffic: (name: string, b: { quota: Quota; used?: number; clearAdjust?: boolean }) => call<{ quota: Quota }>("PUT", `/hosts/${encodeURIComponent(name)}/traffic`, b),
  deleteHostTraffic: (name: string) => call("DELETE", `/hosts/${encodeURIComponent(name)}/traffic`),
  trafficRanking: () => call<{ hosts: HostTraffic[] }>("GET", "/traffic"),
  createHost: (b: HostBody) => call("POST", "/hosts", b),
  /** 用 root 接入新主机：密码或私钥只用这一次，不保存。返回等批准的接入请求。 */
  onboardHost: (b: Omit<HostBody, "credential"> & OneTimeLogin) => call<{ requests: Req[] }>("POST", "/hosts/onboard", b),
  updateHost: (b: HostBody) => call("PUT", "/hosts/" + encodeURIComponent(b.name), b),
  saveHostAlias: (name: string, alias: string) => call<{ alias: string }>("PUT", `/hosts/${encodeURIComponent(name)}/alias`, { alias }),
  saveHostBilling: (name: string, b: Billing) => call("PUT", `/hosts/${encodeURIComponent(name)}/billing`, { provider: b.provider, expires: b.expires, cycle: b.cycle, price: b.price, currency: b.currency, note: b.note, url: b.url }),
  renewHost: (name: string, expires: string) => call<{ expires: string }>("POST", `/hosts/${encodeURIComponent(name)}/billing/renew`, { expires }),
  deleteHost: (name: string) => call("DELETE", "/hosts/" + encodeURIComponent(name)),
  select: (selector: string) => call<{ hosts: string[] }>("GET", "/select" + q({ selector })),
  classify: (b: SubmitBody) => call<Preview>("POST", "/classify", b),
  submit: (b: SubmitBody) => call<Req>("POST", "/requests", b),
  requests: () => call<{ requests: Req[] }>("GET", "/requests" + q({ limit: 200 })),
  request: (id: string) => call<Req>("GET", "/requests/" + id),
  approve: (id: string, digest: string, typed: string) => call<Req>("POST", `/requests/${id}/approve`, { digest, typed }),
  tiers: () => call<TierInfo>("GET", "/tiers"),
  setDefaultTier: (tier: Tier) => call<TierInfo>("PUT", "/tiers/default", { tier }),
  setAgentAuto: (on: boolean) => call<TierInfo>("PUT", "/tiers/agent-auto", { on }),
  crew: () => call<CrewInfo>("GET", "/crew"),
  saveCrewCard: (c: AgentCard) => call<CrewInfo>("PUT", "/crew/cards", c),
  deleteCrewCard: (host: string, kind: string) => call<CrewInfo>("DELETE", `/crew/cards/${encodeURIComponent(host)}/${encodeURIComponent(kind)}`),
  createBot: (b: BotBody & { host: string; container: string }) => call<{ bot: BotCard; requests: Req[] }>("POST", "/crew/bots", b),
  updateBot: (host: string, profile: string, b: BotBody) => call<{ bot: BotCard; requests: Req[] }>("PUT", `/crew/bots/${encodeURIComponent(host)}/${encodeURIComponent(profile)}`, b),
  /** keep：只从列表里移走，不动 Hermes（主机或容器已经没有了时用）。 */
  deleteBot: (host: string, profile: string, keep = false) => call<{ requests: Req[] }>("DELETE", `/crew/bots/${encodeURIComponent(host)}/${encodeURIComponent(profile)}` + (keep ? "?keep=1" : "")),
  /** 选智能体填 host、kind、profile，会提交一条接入的请求，做成了才换；选别的助手填它的令牌名和它是哪台主机上的哪种（不在面板管理的主机上就不填），马上换。 */
  setCrewMain: (m: { name?: string; host?: string; kind?: string; profile?: string }) => call<CrewInfo & { requests?: Req[] }>("PUT", "/crew/main", { name: "", host: "", kind: "", ...m }),
  /** 不接了，或者收起上次没接成的说明。 */
  dropCrewNext: () => call<CrewInfo>("DELETE", "/crew/main/next"),
  crewMemory: (host: string, kind: string) => call<{ home: string; files: string[] }>("GET", "/crew/memory" + q({ host, kind })),
  setAgentTiers: (changes: AgentTierChange[]) => call<TierInfo>("PUT", "/tiers/agents", { changes }),
  setHostTier: (name: string, tier: Tier | "") => call<TierInfo>("PUT", `/hosts/${encodeURIComponent(name)}/tier`, { tier }),
  deny: (id: string, reason: string) => call<Req>("POST", `/requests/${id}/deny`, { reason }),
  cancel: (id: string) => call<Req>("POST", `/requests/${id}/cancel`),
  snippets: () => call<{ snippets: Snippet[] }>("GET", "/snippets"),
  createSnippet: (s: Snippet) => call<Snippet>("POST", "/snippets", s),
  updateSnippet: (s: Snippet) => call<Snippet>("PUT", "/snippets/" + encodeURIComponent(s.name), s),
  deleteSnippet: (name: string) => call("DELETE", "/snippets/" + encodeURIComponent(name)),
  listDir: (host: string, path: string) => call<{ path: string; entries: FileEntry[] }>("GET", "/files" + q({ host, path })),
  readFile: (host: string, path: string) =>
    call<{ path: string; size: number; content?: string; binary?: boolean; truncated: boolean }>("GET", "/files/content" + q({ host, path })),
  /** 下载地址：浏览器直接打开它，带着登录状态下载。 */
  hostAgent: (name: string, action: "install" | "remove") => call<Req>("POST", `/hosts/${encodeURIComponent(name)}/agent`, { action }),
  hostDocker: (name: string) => call<{ status: DockerStatus; ready: boolean; blocked?: string }>("GET", `/hosts/${encodeURIComponent(name)}/docker`),
  installDocker: (name: string) => call<Req>("POST", `/hosts/${encodeURIComponent(name)}/docker`, {}),
  dockerGroup: (name: string) => call<Req>("POST", `/hosts/${encodeURIComponent(name)}/docker/group`, {}),
  hostMaint: (name: string) => call<HostMaint>("GET", `/hosts/${encodeURIComponent(name)}/maint`),
  hostMaintAction: (name: string, action: HostMaintAction) => call<Req>("POST", `/hosts/${encodeURIComponent(name)}/maint`, { action }),
  hostDisk: (name: string, path: string) => call<DiskUsage>("GET", `/hosts/${encodeURIComponent(name)}/disk` + q({ path })),
  hostDiskFiles: (name: string, path: string) => call<DiskFiles>("GET", `/hosts/${encodeURIComponent(name)}/disk/files` + q({ path })),
  hostDiskClean: (name: string) => call<DiskClean>("GET", `/hosts/${encodeURIComponent(name)}/disk/clean`),
  hostDiskCleanRun: (name: string, items: string[]) => call<Req>("POST", `/hosts/${encodeURIComponent(name)}/disk/clean`, { items }),
  hostServices: (name: string) => call<HostServices>("GET", `/hosts/${encodeURIComponent(name)}/services`),
  hostService: (name: string, unit: string) => call<HostServiceDetail>("GET", `/hosts/${encodeURIComponent(name)}/services/detail` + q({ unit })),
  hostServiceAction: (name: string, unit: string, action: HostServiceAction) => call<Req>("POST", `/hosts/${encodeURIComponent(name)}/services`, { unit, action }),
  hostReconnect: (name: string) => call<{ ok: boolean }>("POST", `/hosts/${encodeURIComponent(name)}/reconnect`, {}),
  searchFiles: (host: string, path: string, word: string) => call<{ paths: string[]; truncated: boolean }>("GET", "/files/search" + q({ host, path, q: word })),
  downloadURL: (host: string, path: string) => "/api/v1/files/download" + q({ host, path }),
  uploadFile: (host: string, dir: string, name: string, upload: string) => call<Req>("POST", "/files/upload", { host, dir, name, upload }),
  /** 把暂存好的文件分发到若干台主机的同一个目录下：每个文件一个请求。 */
  fileDistribute: (body: { hosts: string[]; dir: string; files: { name: string; upload: string }[] }) => call<{ requests?: Req[]; error?: string }>("POST", "/files/distribute", body),
  /** 按文件名规则列出各台主机上的文件（只读查询）。query 是 hosts、dir、pattern、depth 拼好的查询串。 */
  /** 和主机上的 AI 编程助手的会话：发一条消息就是提交请求，preview 只看判级。 */
  /** groups 是给群起的名字：成员的编号排好序用 + 连起来 → 名字。 */
  agentChats: () => call<{ chats: ChatBrief[]; groups: Record<string, string> }>("GET", "/agents/chats"),
  nameGroup: (peers: ChatPeer[], name: string) => call<{ name: string }>("PUT", "/agents/groups", { peers: peers.map(({ host, kind, profile }) => ({ host, kind, profile })), name }),
  agentChat: (id: string) => call<AgentChat>("GET", "/agents/chats/" + encodeURIComponent(id)),
  /** 一次助手运行的过程；正在运行的也能取，读到哪里算哪里。 */
  agentSteps: (request: string, host: string) => call<AgentRun>("GET", "/requests/" + encodeURIComponent(request) + "/steps" + q({ host })),
  sendChat: (body: ChatSend) => call<{ chat: AgentChat; requests: Req[]; error?: string }>("POST", "/agents/chats", body),
  previewChat: (body: ChatSend) => call<Preview>("POST", "/agents/chats", { ...body, preview: true }),
  /** 会话里某条回复提到的图片或文档。 */
  chatFileURL: (id: string, turn: number, r: { host: string; kind: string; profile?: string }, path: string) =>
    "/api/v1/agents/chats/" + encodeURIComponent(id) + "/file" + q({ turn: String(turn), host: r.host, kind: r.kind, profile: r.profile, path }),
  /** 一个助手能用的模型和思考强度（上次读到的）；readAgentModels 提交读取的请求。 */
  agentModels: (p: ChatPeer) => call<AgentModels>("GET", "/agents/models" + q({ host: p.host, kind: p.kind, container: p.container, profile: p.profile })),
  readAgentModels: (peers: ChatPeer[]) => call<{ requests: Req[] }>("POST", "/agents/models", { peers }),
  renameChat: (id: string, title: string) => call<AgentChat>("PUT", `/agents/chats/${encodeURIComponent(id)}/title`, { title }),
  findChats: (word: string) => call<{ chats: ChatHit[] }>("GET", "/agents/chats/search" + q({ q: word })),
  /** 一个助手（keys 是它的编号；几个就是群聊）在各个会话里交出来的文件。 */
  chatLibrary: (keys: string[]) => call<{ files: ChatMade[] }>("GET", "/agents/library?" + keys.map((k) => "key=" + encodeURIComponent(k)).join("&")),
  /** 智能体自己记下来的东西（Hermes 的记忆文件）。 */
  botMemory: (host: string, profile: string) => call<{ notes: { name: string; text: string }[] }>("GET", botPath(host, profile) + "/memory"),
  botTasks: (host: string, profile: string) => call<{ tasks: BotTask[] }>("GET", botPath(host, profile) + "/tasks"),
  saveBotTask: (host: string, profile: string, id: string, b: { task: string; cron: string; tz: string; enabled: boolean }) => call<BotTask>(id ? "PUT" : "POST", botPath(host, profile) + "/tasks" + (id ? "/" + encodeURIComponent(id) : ""), b),
  deleteBotTask: (host: string, profile: string, id: string) => call("DELETE", botPath(host, profile) + "/tasks/" + encodeURIComponent(id)),
  deleteChat: (id: string) => call("DELETE", "/agents/chats/" + encodeURIComponent(id)),
  fileCollect: (query: string) => call<{ hosts: CollectHost[]; limit: number }>("GET", "/files/collect?" + query),
  writeFile: (host: string, path: string, content: string, intent: string) => call<Req>("PUT", "/files/content", { host, path, content, intent }),
  audit: (o: { q?: string; types?: string; scope?: "key" | "all"; page?: number; size?: number }) => call<{ records: AuditRecord[]; total: number }>("GET", "/audit" + q(o)),
  speedtest: () => call<SpeedConfig>("GET", "/speedtest"),
  speedtestServers: (q: string) => call<{ servers: SpeedServer[]; service: string }>("GET", `/speedtest/servers?q=${encodeURIComponent(q)}`),
  speedtestOokla: (accept: boolean) => call<OoklaLicense>("PUT", "/speedtest/ookla", { accept }),
  speedtestGeo: (requestId: string, host: string, lang: string) => call<SpeedGeoView>("GET", `/speedtest/geo?request=${encodeURIComponent(requestId)}&host=${encodeURIComponent(host)}&lang=${encodeURIComponent(lang)}`),
  speedtestGeoSetting: (enabled: boolean) => call<{ enabled: boolean; service: string }>("PUT", "/speedtest/geo", { enabled }),
  speedtestReport: (requestId: string, host: string) => call<SpeedResult>("GET", `/speedtest/report?request=${encodeURIComponent(requestId)}&host=${encodeURIComponent(host)}`),
  speedtestTargets: (targets?: SpeedTarget[]) => call<{ targets: SpeedTarget[]; max: number }>(targets ? "PUT" : "GET", "/speedtest/routes", targets ? { targets } : undefined),
  speedtestRetention: (r?: SpeedRetention) => call<{ retention: SpeedRetention; days: number[]; perHost: number[]; stored: number }>(r ? "PUT" : "GET", "/speedtest/retention", r),
  speedtestDelete: (items: { requestId: string; host: string }[], all = false) => call<{ deleted: number }>("POST", "/speedtest/delete", { items, all }),
  runSpeedtest: (p: { hosts: string[]; method: SpeedMethod; sizeMb: number; server: number; install: string[]; routes: boolean; threads: SpeedThreads; ip: SpeedIP }) => call<Req>("POST", "/speedtest", p),
  speedClient: () => call<SpeedClientInfo>("GET", "/speedtest/client"),
  speedClientRun: (host: string, install: boolean, direct?: { hosts: string[]; port: number; sizeMb: number }) =>
    call<{ request: Req; direct?: { port: number; tokens: Record<string, string> } }>("POST", "/speedtest/client/run", { host, install, direct: !!direct, ...direct }),
  speedClientNets: (lang: string) => call<{ enabled: boolean; nets?: Record<string, SpeedGeo> }>("GET", `/speedtest/client/nets?lang=${encodeURIComponent(lang)}`),
  leakStart: () => call<LeakStart>("POST", "/leak/start"),
  leakResult: (lang: string, dns = "") => call<LeakResult>("GET", `/leak/result?lang=${encodeURIComponent(lang)}&dns=${encodeURIComponent(dns)}`),
  schedules: () => call<{ schedules: ScheduleItem[] }>("GET", "/schedules"),
  scheduleRun: (id: string) => call<{ request: Req }>("POST", `/schedules/${encodeURIComponent(id)}/run`),
  scheduleSave: (id: string, b: ScheduleBody) => call<ScheduleView>(id ? "PUT" : "POST", id ? `/schedules/${encodeURIComponent(id)}` : "/schedules", b),
  scheduleDelete: (id: string) => call("DELETE", `/schedules/${encodeURIComponent(id)}`),
  scheduleApprove: (id: string, digest: string) => call<ScheduleView>("POST", `/schedules/${encodeURIComponent(id)}/approve`, { digest }),
  scheduleRevoke: (id: string) => call<ScheduleView>("DELETE", `/schedules/${encodeURIComponent(id)}/approve`),
  leakDNS: () => call<LeakDNSConfig>("GET", "/leak/dns"),
  leakDNSSet: (b: LeakDNSConfig) => call<LeakDNSConfig>("PUT", "/leak/dns", b),
  leakDNSHost: (host: string, lang: string) => call<LeakDNSHost>("POST", `/leak/dns/host?lang=${encodeURIComponent(lang)}`, { host }),
  speedClientResult: (request: string, measure: SpeedClientMeasure) => call<{ ok: boolean }>("PUT", "/speedtest/client/result", { request, measure }),
  speedtestCheck: (hosts: string[]) => call<{ hosts: { host: string; curl: boolean; trace: boolean; error?: string }[] }>("POST", "/speedtest/check", { hosts }),
  oidc: () => call<OIDCView>("GET", "/auth/oidc"),
  saveOIDC: (c: OIDCConfig & { secret: string; clearSecret: boolean }) => call<OIDCView>("PUT", "/auth/oidc", c),
  auditArchive: () => call<AuditArchiveView>("GET", "/audit/archive"),
  setAuditArchive: (p: { maxRecords: number; keepDays: number }) => call<AuditArchiveView>("PUT", "/audit/archive", p),
  panelBackup: () => call<PanelBackupView>("GET", "/panel/backup"),
  setPanelBackup: (b: { enabled: boolean; at?: string; tz?: string; keep?: number; passphrase?: string }) => call<PanelBackupView>("PUT", "/panel/backup", b),
  runPanelBackup: () => call<PanelBackupView>("POST", "/panel/backup/run"),
  deletePanelBackup: (name: string) => call<PanelBackupView>("DELETE", `/panel/backup/${encodeURIComponent(name)}`),
  runAuditArchive: () => call<{ checkpoint: AuditCheckpoint | null }>("POST", "/audit/archive/run"),
  retention: () => call<RetentionView>("GET", "/system/retention"),
  setRetention: (r: Retention) => call<RetentionView>("PUT", "/system/retention", r),
  auditRoutine: () => call<{ record: boolean }>("GET", "/audit/routine"),
  setAuditRoutine: (record: boolean) => call<{ record: boolean }>("PUT", "/audit/routine", { record }),
  auditVerify: () => call<VerifyResult>("GET", "/audit/verify"),
  system: () => call<{ version: string; dev: boolean; paused: boolean; hosts: number; groups: number; snippets: number; secretsAvailable: boolean; publicURL: string; executors: string[]; agentArchs: string[] }>("GET", "/system"),
  pause: () => call("POST", "/system/pause"),
  resume: () => call("POST", "/system/resume"),
  revokeSessions: () => call("POST", "/system/revoke-sessions"),
  reload: () => call("POST", "/system/reload"),
  secrets: () => call<{ secrets: { name: string; updatedAt: string }[]; available: boolean; autoKey?: boolean }>("GET", "/secrets"),
  putSSHSecret: (b: { name: string; user: string; privateKey: string; passphrase: string }) => call("PUT", "/secrets/ssh", b),
  deleteSecret: (name: string) => call("DELETE", "/secrets" + q({ name })),
  containers: (host: string) => call<{ available: boolean; message?: string; fix?: "docker-group"; user?: string; local?: boolean; canFix?: boolean; containers: Container[]; images: Image[] }>("GET", "/containers" + q({ host })),
  containerInspect: (host: string, name: string) => call<ContainerDetail>("GET", "/containers/inspect" + q({ host, name })),
  containerLogs: (host: string, name: string) => call<{ logs: string }>("GET", "/containers/logs" + q({ host, name })),
  containerUpdates: (host: string) => call<{ containers: Record<string, ImageNews> }>("GET", "/containers/updates" + q({ host })),
  volumes: (host: string) => call<{ volumes: Volume[] }>("GET", "/containers/volumes" + q({ host })),
  volumeSizes: (host: string) => call<{ sizes: Record<string, number> }>("GET", "/containers/volumes" + q({ host, sizes: "1" })),
  containerAction: (b: ContainerAction) => call<Req>("POST", "/containers/action", b),
  apps: () => call<{ apps: AppItem[]; categories: string[] }>("GET", "/apps"),
  appAlephPeers: (hosts: string[]) => call<{ hosts: HostApps[] }>("GET", "/apps/installed" + q({ hosts: hosts.join(","), peers: "1" })),
  appsInstalled: (hosts: string[]) => call<{ hosts: HostApps[] }>("GET", "/apps/installed" + q({ hosts: hosts.join(",") })),
  /** 查很多台主机的“已安装”：服务端一次最多 50 台，这里分批查完再合起来。 */
  appsInstalledAll: async (hosts: string[]) => {
    const out: HostApps[] = [];
    for (let i = 0; i < hosts.length; i += 50) out.push(...(await call<{ hosts: HostApps[] }>("GET", "/apps/installed" + q({ hosts: hosts.slice(i, i + 50).join(",") }))).hosts);
    return out;
  },
  appReveal: (host: string, instance: string) => call<{ output: string; fields?: { label: string; value: string }[] }>("GET", "/apps/reveal" + q({ host, instance })),
  setAppPanel: (host: string, instance: string, panel: AppPanel) => call<{ panel: AppPanel | null }>("PUT", "/apps/panel", { host, instance, panel }),
  hostEnv: (name: string) => call<HostEnv>("GET", `/hosts/${encodeURIComponent(name)}/env`),
  /** 只查装了哪些命令（不测网络），比 hostEnv 轻得多。 */
  hostTools: (name: string) => call<HostTools>("GET", `/hosts/${encodeURIComponent(name)}/tools`),
  appInstall: (b: AppInstallBody) => call<AppPlanResult>("POST", "/apps/install", b),
  appAction: (b: AppActionBody) => call<AppPlanResult>("POST", "/apps/action", b),
  hostCheckup: (host: string) => call<Checkup>("GET", `/hosts/${encodeURIComponent(host)}/checkup`),
  checkups: () => call<CheckupAlerts>("GET", "/checkups"),
  hostLogins: (host: string) => call<HostLogins>("GET", `/hosts/${encodeURIComponent(host)}/logins`),
  hostNetwork: (host: string) => call<NetworkView>("GET", `/hosts/${encodeURIComponent(host)}/network`),
  setSiteCheck: (host: string, address: string, on: boolean) => call("PUT", `/hosts/${encodeURIComponent(host)}/site-check`, { address, on }),
  hostPing: (host: string, b: { hide: boolean; preview?: boolean }) => call<AppPlanResult>("POST", `/hosts/${encodeURIComponent(host)}/ping`, b),
  hostSSHCert: (host: string) => call<SSHCertStatus>("GET", `/hosts/${encodeURIComponent(host)}/sshcert`),
  hostSSHCertAction: (host: string, b: { action: SSHCertAction; preview?: boolean }) => call<AppPlanResult>("POST", `/hosts/${encodeURIComponent(host)}/sshcert`, b),
  hostFirewall: (host: string, b: { action: "setup" | "allow" | "remove"; tool?: string; ports: NetPort[]; preview?: boolean }) => call<AppPlanResult>("POST", `/hosts/${encodeURIComponent(host)}/firewall`, b),
  hostSites: (host: string, b: { action: "add" | "update" | "remove" | "install-caddy" | "install-nginx" | "start-caddy" | "start-nginx" | "uninstall-caddy" | "uninstall-nginx"; purge?: boolean; preview?: boolean } & Partial<SiteForm>) => call<AppPlanResult>("POST", `/hosts/${encodeURIComponent(host)}/sites`, b),
  hostCerts: (host: string, b: { action: "dry-run" | "renew" | "force"; name?: string; preview?: boolean }) => call<AppPlanResult>("POST", `/hosts/${encodeURIComponent(host)}/certs`, b),
  hostFail2ban: (host: string, b: { action: "install" | "config" | "unban"; config?: F2BConfig; jail?: string; ip?: string; preview?: boolean }) => call<AppPlanResult>("POST", `/hosts/${encodeURIComponent(host)}/fail2ban`, b),
  hostTailscale: (host: string, b: { action: "install" | "up" | "set" | "down" | "logout" | "uninstall"; options?: TSOptions; secret?: string; preview?: boolean }) => call<AppPlanResult>("POST", `/hosts/${encodeURIComponent(host)}/tailscale`, b),
  hostWireGuard: (host: string, b: WGBody) => call<AppPlanResult>("POST", `/hosts/${encodeURIComponent(host)}/wireguard`, b),
  hostNetLog: (host: string, q: { kind: "access" | "error" | "fail2ban"; server?: string; address?: string }) => call<{ text: string }>("GET", `/hosts/${encodeURIComponent(host)}/netlog?${new URLSearchParams(Object.entries(q).filter((e): e is [string, string] => !!e[1]))}`),
  appConfigure: (b: { host: string; instance: string; params?: Record<string, string>; secrets?: Record<string, string>; ai?: AIConfig; fallback?: ModelRef[]; preview?: boolean }) => call<AppPlanResult>("POST", "/apps/configure", b),
  dnsLookup: (name: string) => call<{ addrs: string[] }>("POST", "/dns", { name }),
  appExpose: (b: AppExposeBody) => call<{ check?: AppExposeCheck; request?: Req }>("POST", "/apps/expose", b),
  /** 应用备份：查看、渲染命令、马上备份、删除、恢复（和服务端的 appBackupBody 对应）。 */
  appBackup: (b: AppBackupBody) => call<{ check?: AppBackupCheck; command?: string; timeoutSec?: number; level?: Level; steps?: PlanStepView[]; request?: Req }>("POST", "/apps/backup", b),
  appBackupCopy: (b: BackupCopyBody) => call<{ check?: BackupCopyCheck; request?: Req }>("POST", "/apps/backup/copy", b),
  appMigrate: (b: AppMigrateBody) => call<{ check?: AppMigrateCheck; request?: Req }>("POST", "/apps/migrate", b),
  /** 一键把 Agent 接到 Hostower 的 MCP 入口（或断开）；预览不签发令牌。 */
  appMCP: (b: { host: string; instance: string; days?: number; disconnect?: boolean; preview?: boolean }) => call<AppPlanResult>("POST", "/apps/mcp", b),
  appAlephResources: (b: { host: string; instance: string; profile: string; op: "connect" | "check" | "disconnect" | "recover"; mode?: "search" | "confirm" | "auto"; local?: string; endpoint?: string; secret?: string; adapterHost?: string; adapter?: string; preview?: boolean }) => call<AppPlanResult>("POST", "/apps/aleph-resources", b),
  /** “记忆”：长期记忆服务里有谁、记了多少、接着哪些 Hermes；hermes 为真时另外列出能接的（要查每台主机）。 */
  appMemory: (host: string, instance: string, hermes?: boolean) => call<MemoryView>("GET", "/apps/memory" + q({ host, instance, hermes: hermes ? 1 : undefined })),
  appMemorySet: (b: MemoryBody) => call<{ check?: MemoryCheck; request?: Req }>("POST", "/apps/memory", b),
  assistantBindings: (host: string, instance: string, hosts: string[]) => call<BindingView>("GET", "/apps/assistant-binding" + q({ host, instance, hosts: hosts.join(",") })),
  setAssistantBinding: (b: BindingBody) => call<{ check?: MemoryCheck; request?: Req }>("POST", "/apps/assistant-binding", b),
  appAgentAPI: (b: { host: string; instance: string; bind: string; port: string; secret: string; preview?: boolean }) => call<AppPlanResult>("POST", "/apps/agentapi", b),
  appSSO: (b: { host: string; instance: string; config: SSOConfig; preview?: boolean }) => call<AppPlanResult>("POST", "/apps/sso", b),
  appAuto: () => call<AppAutoStatus>("GET", "/apps/autoupdate"),
  setAppAuto: (enabled: boolean) => call<AppAutoStatus>("PUT", "/apps/autoupdate", { enabled }),
  setAppAutoOptions: (o: AppAutoOptions) => call<AppAutoStatus>("PUT", "/apps/autoupdate/options", o),
  checkAppAuto: () => call<AppAutoStatus>("POST", "/apps/autoupdate/check"),
  setAppAutoL2: (target: AppAutoTarget, on: boolean) => call<AppAutoStatus>("POST", "/apps/auto/l2", { host: target.host, app: target.app, instance: target.instance, on }),
  approveAppUpdates: (items: Pick<Req, "id" | "digest">[], typed: string) => call<{ requests: Req[] }>("POST", "/apps/auto/approve", { items, typed }),
  setAppAutoExec: (on: boolean) => call<AppAutoStatus>("PUT", "/apps/autoupdate/exec", { on }),
  /** 一种 AI 工具各个供应商现在的模型候选（公开的模型目录）；查不到时 providers 是空的。 */
  appModels: (kind: string) => call<{ providers: Record<string, string[]>; at?: string; error?: string }>("GET", `/apps/models?kind=${encodeURIComponent(kind)}`),
  appSecrets: () => call<{ secrets: { name: string; updatedAt: string }[]; available: boolean }>("GET", "/appsecrets"),
  putAppSecret: (name: string, value: string) => call("PUT", "/appsecrets", { name, value }),
  deleteAppSecret: (name: string) => call("DELETE", "/appsecrets" + q({ name })),
  registries: () => call<{ registries: Registry[]; available: boolean }>("GET", "/registries"),
  putRegistry: (b: { name: string; server: string; username: string; password: string }) => call("PUT", "/registries", b),
  deleteRegistry: (name: string) => call("DELETE", "/registries" + q({ name })),
  notifyList: () => call<{ channels: NotifyChannel[]; status: Record<string, NotifyStatus>; events: NotifyEvent[]; defaults: string[]; available: boolean }>("GET", "/notify"),
  notifySave: (c: NotifyChannel, secret: NotifySecret) =>
    c.id ? call<NotifyChannel>("PUT", `/notify/${c.id}`, { ...c, secret }) : call<NotifyChannel>("POST", "/notify", { ...c, secret }),
  notifyPushKey: () => call<{ key: string }>("GET", "/notify/webpush"),
  notifyDelete: (id: string) => call("DELETE", `/notify/${id}`),
  notifyTest: (id: string) => call("POST", `/notify/${id}/test`),
  alertLines: () => call<AlertLinesConfig>("GET", "/alert-lines"),
  setMaintenance: (host: string, until: number) => call("PUT", `/hosts/${encodeURIComponent(host)}/maintenance`, { until }),
  endMaintenance: (host: string) => call("DELETE", `/hosts/${encodeURIComponent(host)}/maintenance`),
  setAlertLines: (host: string, lines: AlertLines) => call<AlertLinesConfig>("PUT", "/alert-lines", { host, lines }),
  chatBot: () => call<ChatBot>("GET", "/chatbot"),
  setChatBot: (b: { enabled: boolean; channel: string; ttlDays: number }) => call<ChatBot>("PUT", "/chatbot", b),
  chatPair: () => call<ChatBot>("POST", "/chatbot/pair"),
  chatUnbind: () => call<ChatBot>("DELETE", "/chatbot/binding"),
  auditForward: () => call<AuditForwardView>("GET", "/audit-forward"),
  auditForwardSet: (b: { kind: string; proto: string; addr: string; url: string; token?: string; clearToken?: boolean }) => call<AuditForwardView>("PUT", "/audit-forward", b),
  metricsToken: () => call<MetricsTokenView>("GET", "/metrics-token"),
  metricsTokenCreate: () => call<MetricsTokenView>("POST", "/metrics-token", {}),
  metricsTokenDelete: () => call<MetricsTokenView>("DELETE", "/metrics-token"),
  mcpTokens: () => call<{ tokens: MCPToken[]; endpoint: string }>("GET", "/mcp/tokens"),
  mcpTokenCreate: (name: string, days: number) => call<{ token: string; info: MCPToken; endpoint: string }>("POST", "/mcp/tokens", { name, days }),
  chatTokens: () => call<{ tokens: MCPToken[]; url: string }>("GET", "/chat-tokens"),
  chatTokenCreate: (name: string, days: number) => call<{ token: string; info: MCPToken; url: string }>("POST", "/chat-tokens", { name, days }),
  chatTokenRevoke: (id: string) => call("DELETE", `/chat-tokens/${encodeURIComponent(id)}`),
  mcpTokenRevoke: (id: string) => call("DELETE", `/mcp/tokens/${encodeURIComponent(id)}`),
  update: () => call<UpdateStatus>("GET", "/system/update"),
  setUpdate: (auto: boolean) => call<UpdateStatus>("PUT", "/system/update", { auto }),
  checkUpdate: () => call<UpdateStatus>("POST", "/system/update/check"),
  applyUpdate: () => call<UpdateStatus>("POST", "/system/update/apply"),
  self: () => call<SelfStatus>("GET", "/system/self"),
  panel: () => call<PanelView>("GET", "/system/panel"),
  savePanel: (values: Record<string, string>) => call<PanelView>("PUT", "/system/panel", values),
  restart: (force: boolean) => call<{ ok: boolean; started: number }>("POST", "/system/restart", { force }),
  /** 流式上传镜像包，带进度。 */
  upload: (file: File, onProgress: (fraction: number) => void) =>
    new Promise<UploadInfo>((resolve, reject) => {
      const xhr = new XMLHttpRequest();
      xhr.open("POST", "/api/v1/uploads" + q({ name: file.name }));
      xhr.setRequestHeader("X-Hostower", "1");
      xhr.setRequestHeader("Content-Type", "application/octet-stream");
      xhr.upload.onprogress = (e) => e.lengthComputable && onProgress(e.loaded / e.total);
      xhr.onerror = () => reject(new ApiError(0, t("上传中断")));
      xhr.onload = () => {
        let data: { error?: string } & Partial<UploadInfo> = {};
        try { data = JSON.parse(xhr.responseText); } catch { /* 非 JSON */ }
        if (xhr.status >= 200 && xhr.status < 300) resolve(data as UploadInfo);
        else reject(new ApiError(xhr.status, data.error ? ts(data.error) : t("上传失败（{status}）", { status: xhr.status })));
      };
      xhr.send(file);
    }),
  logout: () => call("POST", "/auth/logout"),
  devLogin: (token: string) => call<{ user: User }>("POST", "/auth/dev", { token }),
  passwordLogin: (name: string, password: string) => call<{ user?: User; totp?: boolean; ticket?: string }>("POST", "/auth/password/login", { name, password }),
  passwordTOTP: (ticket: string, code: string) => call<{ user: User }>("POST", "/auth/password/totp", { ticket, code }),
  factors: () => call<AuthFactors>("GET", "/auth/factors"),
  sessions: () => call<{ sessions: PanelSession[] }>("GET", "/auth/sessions"),
  endSession: (id: string) => call("DELETE", `/auth/sessions/${id}`),
  setMethods: (m: Methods) => call<{ methods: Methods }>("PUT", "/auth/methods", m),
  setPassword: (password: string) => call("POST", "/auth/password", { password }),
  setUsername: (name: string) => call<{ name: string }>("POST", "/auth/username", { name }),
  verifyTOTP: (code: string) => call("POST", "/auth/verify/totp", { code }),
  verifyPassword: (password: string) => call("POST", "/auth/verify/password", { password }),
  totpBegin: () => call<{ secret: string; uri: string }>("POST", "/auth/totp/begin"),
  totpFinish: (code: string) => call("POST", "/auth/totp/finish", { code }),
  totpRemove: () => call("DELETE", "/auth/totp"),
  deletePasskey: (id: number) => call("DELETE", `/auth/passkeys/${id}`),

  // ---- Passkey（WebAuthn）流程 ----
  async login() {
    const c = await call<Ceremony>("POST", "/auth/login/begin");
    const cred = await getCredential(c.options.publicKey);
    return call<{ user: User }>("POST", "/auth/login/finish" + q({ ceremony: c.ceremony }), cred, true);
  },
  async reauth() {
    const c = await call<Ceremony>("POST", "/auth/reauth/begin");
    const cred = await getCredential(c.options.publicKey);
    return call("POST", "/auth/reauth/finish" + q({ ceremony: c.ceremony }), cred, true);
  },
  async addPasskey(name: string) {
    const c = await call<Ceremony>("POST", "/auth/passkeys/begin");
    const cred = await createCredential(c.options.publicKey);
    return call("POST", "/auth/passkeys/finish" + q({ ceremony: c.ceremony, name }), cred, true);
  },
};

type PKC = typeof PublicKeyCredential & {
  parseCreationOptionsFromJSON?: (o: unknown) => PublicKeyCredentialCreationOptions;
  parseRequestOptionsFromJSON?: (o: unknown) => PublicKeyCredentialRequestOptions;
};

function pkc(): PKC {
  const P = window.PublicKeyCredential as PKC | undefined;
  if (!P || !P.parseCreationOptionsFromJSON || !P.parseRequestOptionsFromJSON) {
    throw new ApiError(0, t("这个浏览器不支持 Passkey，请换用较新的浏览器"));
  }
  return P;
}

async function createCredential(options: unknown): Promise<string> {
  const publicKey = pkc().parseCreationOptionsFromJSON!(options);
  const cred = await navigator.credentials.create({ publicKey }).catch(() => null);
  if (!cred) throw new ApiError(0, t("Passkey 注册被取消"));
  return JSON.stringify((cred as PublicKeyCredential).toJSON());
}

async function getCredential(options: unknown): Promise<string> {
  const publicKey = pkc().parseRequestOptionsFromJSON!(options);
  const cred = await navigator.credentials.get({ publicKey }).catch(() => null);
  if (!cred) throw new ApiError(0, t("Passkey 验证被取消"));
  return JSON.stringify((cred as PublicKeyCredential).toJSON());
}

/** MCP 令牌（外部 AI 助手连 /mcp 用）。令牌本体只在签发时返回一次。expiresAt 没有表示永久。 */
/** linked：一键接入签发的令牌（面板存着它，写进了某个 Agent）。 */
export type MCPToken = { id: string; userId: string; userName: string; name: string; createdAt: string; expiresAt?: string; lastUsedAt?: string; linked?: boolean; main?: boolean; bot?: string };

/** 聊天命令（Telegram 机器人）的设置、绑定和运行状态。 */
export type ChatBot = {
  enabled: boolean;
  channel: string;
  ttlDays: number;
  /** expiresAt 没有表示永久有效。 */
  binding?: { chatUserId: number; chatName: string; userId: string; userName: string; boundAt: string; expiresAt?: string };
  pairing?: { code: string; expiresAt: string };
  running: boolean;
  lastError?: string;
  botUsername?: string;
  channels: { id: string; name: string; enabled: boolean }[];
};

/** 指标历史的保留时长（天）。 */
export type QuotaMode = "out" | "in" | "sum" | "max";
/** 一台主机的月流量配额。adjust 是校准差额（字节），只对 adjustStart 开始的周期有效。 */
export interface Quota {
  v?: number; limit: number; unit: "GB" | "TB"; base: 1000 | 1024; mode: QuotaMode; resetDay: number; iface: string; thresholds: number[];
  adjust?: number; adjustStart?: string;
}
/** 本周期的用量。字节；start 含、end 不含。projected 为 0 表示数据还不够。 */
export interface QuotaStatus {
  limit: number; used: number; in: number; out: number; pct: number; projected: number; window: number; start: string; end: string; daysLeft: number;
  mode: QuotaMode; unit: "GB" | "TB"; base: 1000 | 1024; adjusted: boolean; thresholds: number[];
}
export interface DayTraffic { day: string; in: number; out: number }
export interface PeriodTraffic { start: string; end: string; in: number; out: number }
export interface TrafficView {
  quota: Quota | null; status?: QuotaStatus | null; days: DayTraffic[]; periods: PeriodTraffic[]; start: string; end: string;
  ifaces: string[]; modes: QuotaMode[]; defaultThresholds: number[];
}
export interface HostTraffic { host: string; start: string; end: string; in: number; out: number; quota?: QuotaStatus }
export interface Retention { fineDays: number; coarseDays: number }
export interface RetentionView { retention: Retention; fine: number[]; coarse: number[]; stored: number }

/** 一台主机的一次测速结果（速率是比特每秒）。 */
export interface SpeedRetention { days: number; perHost: number }
export type SpeedMethod = "ookla" | "cloudflare" | "client" | "direct";
/** “这台设备”测速：面板看到的来源地址、能不能追踪、面板前面有没有反向代理，以及可选的数据量。 */
export interface SpeedClientInfo { ip: string; traceable: boolean; proxy: boolean; sizes: number[]; seconds: number; pings: number; directPort: number; directWait: number; directMax: number }
/** 浏览器量到的数字（这台设备 ↔ 面板）。 */
export interface SpeedClientMeasure { pings: number[]; lost?: number; down?: SpeedTransfer; up?: SpeedTransfer; proto?: string; conn?: string; loadedDown?: number; loadedUp?: number }
/** segs、retrans、tcpRtt 只有直连测速有：主机从下载用的 TCP 连接上读的数据段数、重发数和往返时间。 */
export interface SpeedClient extends SpeedClientMeasure { ip?: string; proxy?: boolean; segs?: number; retrans?: number; tcpRtt?: number }
/** 从主机 ping 这台设备的结果；recv 为 0 是对方不回应。 */
export interface SpeedBack { sent: number; recv: number; min?: number; avg?: number; max?: number; jitter?: number }
export type SpeedThreads = "single" | "multi";
/** 空是自动（按系统默认）。 */
export type SpeedIP = "" | "4" | "6";
export interface SpeedResult { requestId: string; host: string; ts: number; pingMs: number; downBps: number; upBps: number; sizeMb: number; method: SpeedMethod; server?: string; threads?: SpeedThreads | ""; ip?: SpeedIP; clientIp?: string; error?: string; detail?: SpeedDetail }
export interface SpeedConfig {
  results: SpeedResult[]; sizes: number[]; server: string; retention: SpeedRetention; targets: SpeedTarget[]; maxTargets: number;
  geo: boolean; geoService: string; ookla: OoklaLicense; searchService: string; presets: SpeedPreset[];
}
/** 常用的路由追踪目标：城市和运营商是中文原文，显示时翻译。 */
export interface SpeedPreset { city: string; isp: string; target: string }
/** 所有者有没有接受 Speedtest by Ookla 的许可协议和隐私政策。 */
export interface OoklaLicense { accepted: boolean; by?: string; at?: string; version: string; terms: string; privacy: string }
/** 搜到的 Ookla 测速服务器（第三方给的文字，只按纯文本显示）。 */
export interface SpeedServer { id: number; sponsor: string; name: string; country: string; cc?: string; host?: string; distance?: number }
/** Ookla 测速的明细。 */
export interface SpeedOokla {
  server: { id: number; name?: string; location?: string; country?: string; host?: string; ip?: string };
  isp?: string; packetLoss?: number; jitter: number; low?: number; high?: number; downLatency?: number; upLatency?: number; url?: string;
  /** system：主机上已经装好的官方程序；pinned：Hostower 下载的锁定版本。 */
  binary?: "system" | "pinned"; version?: string;
}
/** 测速明细。时间都是毫秒；远端来的字段（IP、节点、路由）只按纯文本显示。 */
export interface SpeedDetail {
  v: number;
  pings: { dns: number; tcp: number; tls: number; wait: number }[];
  down?: SpeedTransfer;
  up?: SpeedTransfer;
  net: { ip?: string; loc?: string; colo?: string; http?: string; tls?: string; serverIp?: string };
  routes?: SpeedRoute[];
  ookla?: SpeedOokla;
  back?: SpeedBack;
  client?: SpeedClient;
}
export interface SpeedTransfer { bytes: number; ms: number; ttfb?: number; bps: number; conns?: number }
export interface SpeedHop { n: number; ip?: string; ms?: number; net?: string; sent?: number; lost?: number }
export interface SpeedRoute { target: string; name?: string; dir?: "return"; hops: SpeedHop[]; nets: string[]; line?: string; error?: string }
/** 节点地区：第三方查询服务给的文字，只按纯文本显示。 */
export interface LeakStart { ip: string; port: number; seconds: number; proxy: boolean; container: boolean; geo: boolean; stunError?: string; dns?: { zone: string; port: number; id?: string; error?: string } }
/** DNS 泄露检测的设置：zone 为空表示没开。 */
export interface LeakDNSConfig { zone: string; port: number }
export interface LeakDNSHost { zone: string; port: number; error?: string; resolvers?: string[]; geo?: Record<string, SpeedGeo>; geoError?: string }
export interface LeakResult { ip: string; sources: string[]; resolvers?: string[]; geo?: Record<string, SpeedGeo>; service?: string; geoError?: string }
export interface SpeedGeo { country?: string; cc?: string; region?: string; city?: string; isp?: string; as?: string; net?: string }
export interface SpeedGeoView { enabled: boolean; service: string; hops?: Record<string, SpeedGeo>; routes?: SpeedRoute[]; error?: string }
export interface SpeedTarget { name: string; target: string }

/** OIDC 登录的设置（客户端密钥不在这里，只有有没有设置）。 */
export interface OIDCConfig { enabled: boolean; name: string; issuer: string; clientId: string; allowed: string[]; hasSecret?: boolean }
export interface OIDCView { config: OIDCConfig; redirectUrl: string; secretsAvailable: boolean }

/** 一次审计归档留下的检查点。 */
export interface AuditCheckpoint { upto: number; hash: string; first: number; file: string; sha256: string; records: number; createdAt: string }
export interface AuditArchiveView {
  policy: { maxRecords: number; keepDays: number }; maxRecordChoices: number[]; keepDayChoices: number[];
  checkpoints: AuditCheckpoint[]; archives: number; archivedRecords: number; records: number;
}

// ---------- 应用市场 ----------
export interface AppParam { name: string; title: string; type: "port" | "string" | "enum" | "secret" | "bind"; default?: string; options?: string[]; hint?: string; env?: string; optional?: boolean;
  /** “参数名=值”：那个参数选了这个值，这一项才用得上、才显示。 */
  when?: string }
export interface AppItem {
  name: string; version: string; title: string; category: string; icon: string; logo?: string; logoFill?: boolean; summary: string; description: string; preview?: boolean;
  type: AppType; params: AppParam[] | null; npm?: { package: string; version: string; bins: string[]; node: number }; script?: { bins: string[]; home: string }; binary?: { bins: string[] }; notes?: string; permissions: Finding[];
  /** 统一登录服务（Authelia）：“已安装”里多一个“统一登录”的设置。 */
  sso?: boolean;
  /** 能在“已安装”里一键接入 Hostower 的 MCP 入口。 */
  mcp?: boolean;
  /** 不适合对公网开放：监听地址不给 0.0.0.0。 */
  private?: boolean;
  /** AI 命令行工具的配置方式：供应商预置、订阅登录命令。 */
  ai?: { kind: string; login?: string; loginHint?: string; providers: AIProvider[]; vault?: boolean };
  /** 升级说明；blockFrom 里的旧版本不能原地升级。 */
  upgrade?: { note?: string; blockFrom?: string[] };
  /** 项目主页或文档。 */
  homepage?: string;
}
/** 按一个实例的参数渲染好的上手指南。local 表示只在主机本机监听；private 表示不适合对公网开放，不提示怎么开放。 */
export interface AppGuide {
  open: { title: string; scheme: "http" | "https"; port: string; path: string; local?: boolean; addr?: string; panel?: boolean; inApp?: string }[];
  account?: string; steps: string[]; reveal?: { title: string; hint?: string; auto?: boolean }; private?: boolean;
}
/** 文件收集：一台主机上匹配规则的文件；size 是 -1 表示主机给不出大小。 */
export interface CollectHost { host: string; files: { path: string; size: number }[]; truncated?: boolean; error?: string }
/** 主机环境检测：装了哪些命令、各家模型接口能不能用。 */
export interface EnvTool { name: string; title: string; kind: "ai" | "runtime"; app?: string; installed: boolean; path?: string; version?: string; signed?: boolean }
export interface EnvService { id: string; title: string; used?: string; state: "ok" | "blocked" | "unreachable" | "unknown"; code: number }
/** 网站检测：region 是网站认为主机所在的区；note 是补充结论（netflix 的 full / originals）。 */
export interface EnvSite { id: string; title: string; group: string; state: EnvService["state"]; code: number; region?: string; note?: string }
/** 出口：type 是地址类型（hosting、residential、business、wireless、vpn…），risk 是 0～100 的风险分，-1 表示没查到。 */
export interface EnvIP { ip: string; country?: string; colo?: string; asn?: string; provider?: string; city?: string; region?: string; type?: string; proxy?: boolean; risk: number }
/** 出口：IPv4 和 IPv6 分开查，没有的为空。 */
export interface EnvEgress { v4?: EnvIP; v6?: EnvIP; warp?: boolean }
/** AI 服务把主机当成哪个区；restricted 表示在内置的不支持地区名单里。 */
export interface EnvAIRegion { id: string; region: string; restricted?: boolean }
export interface EnvRisk { id: string; state: "ok" | "warn" | "unknown"; code?: number }
export interface HostTools { tools: EnvTool[]; checkedAt: number }
export interface HostEnv { tools: EnvTool[]; services: EnvService[]; sites: EnvSite[]; egress: EnvEgress; ai?: EnvAIRegion[]; risks?: EnvRisk[]; restricted?: string[]; checkedAt: number }
export interface AIProvider { id: string; title: string; baseUrl?: string; models?: string[]; key: "required" | "optional"; note?: string; custom?: boolean; apis?: string[] }
export interface AIConfig { provider: string; baseUrl?: string; model?: string; smallModel?: string; secret?: string; api?: string }
/** 应用怎么装：compose 是容器应用；npm 和 script（上游自己的安装脚本）都是装进登录账号目录的命令行工具。 */
export type AppType = "compose" | "npm" | "script" | "binary";
export const isCliApp = (t: AppType) => t !== "compose";
export interface AppRecord { app: string; version: string; type: AppType; instance: string; params?: Record<string, string>; tags?: Record<string, string>; bins?: string[]; envs?: string[]; config?: Record<string, string>;
  binding?: { alephHost: string; aleph: string; hermesHost: string; hermes: string };
  /** 这个实例已经迁到了哪台主机（迁走以后这里的不再启动、不再更新）。 */
  movedTo?: string }
export interface AppInstalled extends AppRecord { searchOwner?: string; searchPeers?: string[]; containers: { name: string; state: string; status: string; ports: string }[]; update?: string; blocked?: string; rebuilt?: boolean; upstream?: string; newer?: string; known: boolean; /** 长期记忆服务：有“记忆”。 */ memory?: boolean; guide?: AppGuide; panel?: AppPanel; backup?: AppBackupBrief;
  /** 从当前实例核实的镜像版本和更新后的镜像版本，仅供展示。 */
  imageVersion?: string; imageUpdate?: string;
  /** 主机上有几份备份（连恢复前自动另存的）、有没有开着的定时备份：卸载时要用。 */
  backups?: number; backupSchedule?: boolean }
/** 列表上的备份概况；没有数据的应用没有这一项。problem：定时备份没有按时做成。 */
export interface AppBackupBrief { at?: string; scheduled?: boolean; problem?: "failed" | "skipped" | "late" }
/** “记忆”页的数据（和服务端 gateway/appmemory.go 的 memoryView 对应）：只有名字、数量、时间和大小，没有记忆内容。 */
export interface MemoryLink { host: string; instance: string; size: number; state: "ok" | "moved" | "stopped" | "offline" | "missing" }
export interface MemoryPerson {
  id: string; name: string; gone?: boolean;
  /** 密钥换到一半，新旧两把都能用。 */
  rotating?: boolean;
  /** 这次没读到数字时没有；last 是 Unix 秒，没有时是 0。 */
  count?: { n: number; last: number; todo: number; queue: number; bad: number; bytes: number };
  links: MemoryLink[];
}
export interface MemoryHermes { host: string; instance: string; state: "ok" | "linked" | "stopped" | "tunnel" | "offline"; person?: string; other?: string; bind?: boolean }
export interface MemoryView {
  state: "ok" | "starting" | "unhealthy" | "stopped" | "missing" | "offline" | "unreadable"; keysOff?: boolean; at?: string; bytes?: number;
  /** 还没做完的请求。 */
  busy?: string;
  max: number; sizes: number[]; people: MemoryPerson[]; hermes?: MemoryHermes[]; offline?: string[];
}
export type MemoryOp = "add" | "readd" | "rotate" | "remove" | "clear" | "repair" | "retry" | "connect" | "disconnect" | "size" | "forget";
export interface MemoryBody { host: string; instance: string; op: MemoryOp; person?: string; name?: string; link?: { host: string; instance: string }; size?: number; preview?: boolean }
/** 预览：bind 不为空表示会把监听地址改成它，relink 是会一起重新接上的 Hermes 个数。 */
export interface MemoryCheck { level: Level; steps: PlanStepView[]; bind?: string; relink?: number }
export interface BindingPeer {
  host: string; instance: string; route: "docker" | "tunnel" | "https" | "manual";
  key?: string; alephURL?: string; hermesURL?: string; reason?: string; bound?: boolean;
}
export interface BindingView {
  peers: BindingPeer[]; offline: string[]; problem?: string;
  binding?: { id: string; host: string; instance: string };
}
export interface BindingBody {
  host: string; instance: string; peerHost: string; peer: string; op: "bind" | "unbind"; preview: boolean;
  key?: string; route?: BindingPeer["route"]; alephURL?: string; hermesURL?: string; id?: string;
}
/** 所有者给实例设的面板地址（和服务端的 apps.PanelSetting 对应）：直接访问时覆盖端口、路径；完整地址；经由 SSH 隧道。 */
export interface AppPanel { mode: "direct" | "url" | "ssh"; url?: string; port?: string; path?: string; localPort?: string }
/** 应用迁移：检查结果里旧主机上一个容器实际挂载的一项，以及它的去向。 */
export interface MigrateMount { container: string; type: string; source: string; dest: string; class: "item" | "host" | "shared" | "anon" | "system" | "other"; item?: string }
export interface MigrateItem { kind: "volume" | "path"; name: string; size?: string }
export interface AppMigrateCheck {
  app: string; version: string; addr: string; needKB: number;
  source: { images: { ref: string; id: string; pull?: string }[]; items: MigrateItem[]; skipped?: string[]; arch: string; user: string; ip?: string;
    mounts: MigrateMount[]; hostMounts: string[]; loose?: string[]; looseCount?: number };
  target: { docker: boolean; compose: boolean; ssh: boolean; arch: string; exists: boolean; volumes?: string[]; freeKB: number; ip?: string; from?: string; missing: string[]; reach: string };
  secrets: { name: string; title: string }[];
  blockers: string[]; warnings: string[];
  level?: Level; steps?: { title: string; host: string; command: string; undo?: string; level: Level }[];
}
export interface PlanStepView { title: string; host: string; command: string; undo?: string; level: Level }
export interface AppBackupBody {
  host: string; instance: string; mode: "check" | "command" | "run" | "delete" | "prune" | "preview" | "restore";
  items?: string[]; keep?: number; pause?: boolean; backup?: string; withVersion?: boolean;
}
/** 主机上的一份备份；before 表示它是恢复之前自动另存的。 */
export interface AppBackupItem { name: string; path: string; at: string; bytes: number; before?: boolean; items: string[]; version?: string }
export interface AppBackupCheck {
  app: string; version: string; items: MigrateItem[]; hostMounts: string[]; shared: string[]; anon: number; skipped: string[]; backups: AppBackupItem[]; freeKB: number;
  schedule?: ScheduleView & { spec: { items: string[]; keep: number; pause: boolean } };
}
/** 用另一台主机的域名公开一个应用：检查和预览的结果（和服务端的 exposeView 对应）。 */
export interface AppExposeCheck {
  tunnel: string; via: "wireguard" | "tailscale"; port: number; bind: string; server: string; sni: boolean; url: string;
  level?: Level; steps?: { title: string; host: string; command: string; undo?: string; level: Level }[];
  /** 应用主机上会一起改成转发到隧道地址的站点；manual 是会连不上、却没法自动改的（每条是原因）。 */
  retarget?: string[]; manual?: string[];
  /** 应用有“对外地址”参数时：它现在的值。 */
  public?: { current: string };
}
export interface AppExposeBody { host: string; instance: string; entry: string; domain: string; mode: "check" | "preview" | "submit"; publicUrl?: boolean }
export interface AppMigrateBody { from: string; instance: string; to: string; addr?: string; items?: string[]; secrets?: Record<string, string>; ack?: boolean; mode: "check" | "preview" | "submit" }
/** 面板自动备份自己：设置、上一次的结果和已有的备份文件。 */
export interface PanelBackupView {
  enabled: boolean; at?: string; tz?: string; keep?: number; next?: string; running: boolean;
  last?: { at: string; name?: string; error?: string }; dir: string; noKey: boolean; usable: boolean;
  files: { name: string; at: string; bytes: number; auto: boolean }[];
}
export interface HostApps { host: string; installed: AppInstalled[]; copies?: BackupCopy[]; error?: string }
/** 从 from 那台主机复制来的一份应用备份。 */
export interface BackupCopy { from: string; instance: string; name: string; app?: string; version?: string; at: string; before?: boolean; bytes: number }
export interface BackupCopyBody { host: string; from?: string; instance: string; backup: string; to?: string; addr?: string; mode: "check" | "submit" | "delete" }
export interface BackupCopyCheck { bytes: number; freeKB: number; addr: string; local?: boolean; blockers: string[]; level?: Level; steps?: PlanStepView[] }
export interface AppInstallTarget { host: string; instance: string; params: Record<string, string>; secrets: Record<string, string>; version?: string; ai?: AIConfig }
export interface AppInstallBody { app: string; targets: AppInstallTarget[]; preview?: boolean }
export type AppActionName = "start" | "stop" | "restart" | "update" | "uninstall" | "purge";
export interface AppActionBody { action: AppActionName; targets: { host: string; instance: string }[]; version?: string; preview?: boolean; removeOld?: boolean; backup?: boolean;
  /** 更新前备份时，更新成功后每个应用只留最近几份；不填就都留着。 */
  backupKeep?: number;
  /** 卸载时连主机上的备份一起删。 */
  dropBackups?: boolean }
export interface AppAutoTarget { host: string; app: string; instance: string }
export interface AppAutoGrant extends AppAutoTarget { by: string; at: string; stale?: boolean }
export interface AppAutoStatus { l2?: AppAutoGrant[]; enabled: boolean; running: boolean; intervalHours: number; submitted: number; lastRun?: number; error?: string; exec: { on: boolean; by?: string; at?: string }; options: AppAutoOptions }
/** 自动发起的更新怎么做：先备份数据、更新成功后删掉换下来的镜像。 */
export interface AppAutoOptions { backup: boolean; removeOld: boolean }
export interface AppPlanResult {
  level?: Level; targets?: { host: string; command: string; compose?: string; level: Level; findings: Finding[] }[];
  requests?: Req[] | number; error?: string;
  /** 预览时提交之前要知道的事（比如改完以后会连不上的站点）。 */
  notes?: string[];
}

// ---------- 主机的网络入口 ----------
export interface NetPort { port: number; proto: "tcp" | "udp" }
export type SiteServer = "caddy" | "nginx";
export type SiteKind = "proxy" | "static" | "redirect";
export type SiteTLS = "auto" | "internal" | "le" | "custom" | "http";
export interface SNIRoute { port: number; caddy: number; file: string; names: string[] }
export interface NetSite { server: SiteServer; address: string; kind: SiteKind; target: string; tls: SiteTLS; maxBody?: number; hsts?: boolean; keepHttp?: boolean; perm?: boolean; auth?: string; bypass?: string[];
  /** 经 nginx 按域名分流对外时，外面访问用的域名（不带端口）。 */
  public?: string;
  /** 转发到这台主机上的地址:端口，却没有程序在那里监听（打开会 502）。 */
  down?: boolean }
/** “添加站点”的表单，和服务端的 netcfg.SiteRequest 对应。 */
export interface SiteForm {
  server: SiteServer; address: string; kind: SiteKind; port: number; upstream: string; dir: string; url: string; tls: SiteTLS;
  email: string; agree: boolean; cert: string; key: string; maxBody: number; hsts: boolean; keepHttp: boolean; perm: boolean;
  /** 需要先经统一登录（Authelia）：它所在的地址（空表示本机）和端口，以及不用登录的路径前缀。 */
  auth: boolean; authUpstream: string; authPort: number; bypass: string[];
  /** 443 由 nginx 按域名分流给 Caddy：站点放在 Caddy 的端口上，并把域名加进分流表。 */
  viaSni?: boolean;
  /** 防火墙还没放行站点要用的端口时，在同一个请求里先放行。 */
  openFirewall?: boolean;
}
/** 统一登录（Authelia）的设置，和服务端的 apps.SSOConfig 对应。 */
export interface SSOClient { id: string; name: string; redirects: string[]; auth: "none" | "client_secret_basic" | "client_secret_post"; secret?: string }
export interface SSOConfig { policy: "two_factor" | "one_factor"; passkey: boolean; clients: SSOClient[]; autheliaUI?: boolean }
export interface NetCert { name: string; domains: string[]; expiry: string; days: number; valid: boolean }
export interface F2BJail { name: string; failed: number; totalFailed: number; banned: number; totalBanned: number; ips: string[] }
export interface F2BConfig { bantime: number; findtime: number; maxretry: number; ignore: string[]; jails: string[] }
export interface TSOptions { hostname: string; acceptRoutes: boolean; acceptDns: boolean; ssh: boolean }
/** WireGuard 的对端；handshake（Unix 秒，0 表示没握过手）、rx、tx 只在网卡运行时有。 */
export interface WGPeer { publicKey: string; allowedIps: string[]; endpoint: string; keepalive: number; name: string; handshake?: number; rx?: number; tx?: number }
/** WireGuard 网卡。managed：Hostower 建的（只有它能在页面上加删对端、删除）；via：Hostower 就是经它连到这台主机的。 */
export interface WGIface { name: string; managed: boolean; address: string; port: number; publicKey: string; up: boolean; enabled: boolean; peers: WGPeer[]; via: boolean }
export interface WGBody {
  action: "create" | "delete" | "up" | "down" | "peer" | "unpeer" | "uninstall" | "pair" | "linetest";
  iface?: string; address?: string; port?: number; openPort?: boolean; peer?: Partial<WGPeer>; purge?: boolean;
  pairHost?: string; pairIface?: string; endpoint?: string; peerEndpoint?: string; preview?: boolean;
  /** 线路测试：从这台主机分别经这些地址 ping 对方。 */
  lines?: LineTarget[];
}
export interface LineTarget { via: "ipv4" | "ipv6" | "tunnel"; addr: string }
export interface MetricsTokenView { enabled: boolean; endpoint: string; createdAt?: string; createdBy?: string; token?: string }
/** 安全体检的一项：why 是结论的代号，文字在 pages/HostCheckup.tsx；fix 是能解决它的命令（带到“执行”页）。 */
export interface CheckItem { key: string; level: "crit" | "warn" | "unknown" | "ok"; why: string; args?: Record<string, string>; fix?: string }
export interface Checkup { items: CheckItem[]; at: number }
/** 有要紧项的主机；checking 表示后台还在查。 */
export interface CheckupAlerts { hosts: { host: string; items: CheckItem[] }[]; checking: boolean }
export interface HostLogins {
  sessions: { user: string; tty: string; from: string; at: string; panel?: boolean }[];
  recent: { user: string; tty: string; from: string; at: string; still?: boolean; panel?: boolean; /** 这个来源最近 7 天才第一次出现。 */ new?: boolean }[];
  failed: number;
  failedSrc: "journal" | "file" | "";
  failedTop: { ip: string; count: number }[];
  /** sshd 实际生效的登录方式；登录账号没有免密 sudo 时读不到。 */
  ssh?: { password: boolean; interactive: boolean; rootLogin: "yes" | "prohibit-password" | "forced-commands-only" | "no" };
  fail2ban?: "active" | "inactive" | "none";
}
export interface NetworkView {
  status: {
    os: string; family: string; root: boolean; sudo: boolean; noNewPrivs: boolean; sshPort: number;
    ping: { ignored: boolean; managed: boolean };
    firewall: { tool: "" | "ufw" | "firewalld" | "conflict"; recommended: string; ufwInstalled: boolean; ufwActive: boolean; firewalldInstalled: boolean; firewalldActive: boolean; rules: string[]; unknown: boolean };
    caddy: { installed: boolean; active: boolean; imported: boolean; installable: boolean };
    nginx: { installed: boolean; active: boolean; installable: boolean };
    certbot: { installed: boolean; autoRenew: boolean };
    certs: NetCert[];
    fail2ban: { installed: boolean; active: boolean; installable: boolean; unknown: boolean; jails: F2BJail[]; config: F2BConfig | null; authLog: boolean };
    tailscale: { installed: boolean; active: boolean; installable: boolean; state: "" | "Running" | "NeedsLogin" | "Stopped" | "Starting" | "NeedsMachineAuth"; ips: string[]; name: string; dnsName: string; tailnet: string; version: string; options: TSOptions | null; viaTailscale: boolean };
    wireguard: { installed: boolean; installable: boolean; ifaces: WGIface[] };
    clientIp: string;
    /** 这台主机网卡上的公网地址（IPv4 在前）。 */
    publicAddrs: string[] | null;
    sites: NetSite[];
    /** 443 由 nginx 按域名分流、其中一路转给本机 Caddy 时：分流的端口、Caddy 的端口、分流表所在的文件、已经转给 Caddy 的域名。 */
    sniRoute?: SNIRoute;
    listen: { port: number; addr: string; proc?: string }[];
    docker: { container: string; port: number; proto: string }[];
  };
  keep: NetPort[];
  /** 有通知渠道订阅“网站打不开”，后台才检查站点能不能打开。siteChecks 的键是站点地址，地址是 IP 的不在里面。 */
  siteWatch: boolean;
  siteChecks: Record<string, SiteCheck>;
}
/** 一个站点上次检查的结果。at 是 0 表示还没检查过；problem 为空是能打开，private 是域名指向内网、没有检查。 */
export interface SiteCheck { at: number; problem?: "connect" | "cert" | "http" | "private"; code?: number; ms?: number; error?: string; off?: boolean }

/** 审计外发的设置和现状。 */
export interface AuditForwardView { kind: "" | "syslog" | "webhook" | string; proto: string; addr: string; url: string; hasToken: boolean; pending: number; lastOk: string; lastError: string; lastErrorAt: string }

/** 定时任务。cron、tz、hosts、command 是它的内容；预先批准绑定到 digest。 */
export interface ScheduleBody { name: string; cron: string; tz: string; hosts: string[]; command: string; enabled: boolean; timeoutSec?: number }
export interface ScheduleApproval { digest: string; by: string; byId: string; at: string; devBypass?: boolean }
export type SSHCertAction = "enable" | "disable" | "dropkey" | "restorekey";

/** 一台主机的 SSH 短期证书登录：开没开、最近一次登录用的是证书还是密钥。 */
export interface SSHCertStatus {
  supported: boolean;
  reason?: string;
  /** 空是没开；leaving 是正在停用（等用密钥登录成功才真正关掉）。 */
  state: "" | "on" | "leaving";
  at?: string;
  by?: string;
  /** 最近一次登录用的；空表示面板启动后还没登录过这台主机。 */
  method: "" | "cert" | "key";
  certError?: string;
  authAt?: string;
  fingerprint?: string;
  minutes: number;
}

export interface ScheduleView extends ScheduleBody {
  id: string; createdBy: string; createdAt: string; updatedAt: string; approved?: ScheduleApproval;
  lastRun?: string; lastRequest?: string; lastNote?: string;
  level: Level; digest: string; prior: "ok" | "needed" | "none"; next?: string; problem?: string;
}
/** 定时任务的一次执行。state 是请求的状态；没提交成请求的是 skipped（上一次还没结束）或 error。 */
export interface ScheduleRun { at: string; state: ReqState | "skipped" | "error"; request?: string; manual?: boolean; ms?: number; reason?: string }
/** 列表里的一项：runs 是最近的执行，新的在前；failing 是最近连着失败了几次。 */
/** bot 非空是智能体的定时工作：在和它的会话里改；gone 是智能体已经删掉了，到点不再运行。 */
export interface ScheduleItem extends ScheduleView { runs: ScheduleRun[]; failing?: number; bot?: { host: string; profile: string; name?: string; task: string; gone?: boolean } }
