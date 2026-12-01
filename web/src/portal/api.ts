// 统一登录界面调用的接口：全部是 Authelia 自己的接口（和它自带界面用的一样），这里只换外观。
// 接口的定义对照 Authelia 前端源码（web/src/services），版本跟应用目录里固定的 Authelia 版本一致。
import { t } from "../i18n";

export type Level = 0 | 1 | 2;
export type Method = "totp" | "webauthn" | "mobile_push";
export interface State { username: string; authentication_level: Level; factor_knowledge: boolean; default_redirection_url?: string }
export interface Configuration { available_methods: Method[]; password_change_disabled: boolean; password_reset_disabled: boolean }
export interface UserInfo { display_name: string; emails: string[]; method: Method; has_webauthn: boolean; has_totp: boolean; has_duo: boolean }
export interface PortalConfig { enabled: boolean; brand: string; passkey: boolean }
export interface Elevation { require_second_factor: boolean; skip_second_factor: boolean; can_skip_second_factor: boolean; factor_knowledge: boolean; elevated: boolean; expires: number }
export interface TOTPInfo { created_at: string; last_used_at?: string; issuer: string; algorithm: string; digits: number; period: number }
export interface TOTPOptions { algorithm: string; algorithms: string[]; length: number; lengths: number[]; period: number; periods: number[] }
export interface Credential { id: string; description: string; created_at: string; last_used_at?: string; discoverable: boolean }
export interface ConsentInfo { client_id: string; client_description: string; scopes: string[]; audience: string[]; require_login: boolean; pre_configuration: boolean; claims: string[] | null }

/** 接口出错：status 是 HTTP 状态码，limited 表示被限速（retryAfter 秒后再试）。 */
export class ApiError extends Error {
  constructor(public status: number, message: string, public limited = false, public retryAfter = 0) { super(message); }
}

type Envelope<T> = { status: "OK"; data?: T } | { status: "KO"; message?: string };

async function call<T>(method: string, path: string, body?: unknown): Promise<T> {
  let res: Response;
  try {
    res = await fetch(path, {
      method, credentials: "same-origin",
      headers: body === undefined ? { Accept: "application/json" } : { "Content-Type": "application/json", Accept: "application/json" },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch {
    throw new ApiError(0, t("服务暂时连不上，请检查网络后重试"));
  }
  let env: Envelope<T> | null = null;
  try { env = await res.json(); } catch { /* 不是 JSON */ }
  if (res.status === 429) {
    const ra = Number(res.headers.get("Retry-After") || "0");
    throw new ApiError(429, t("尝试次数太多，请 {n} 秒后再试", { n: Math.max(1, Math.ceil(ra || 30)) }), true, ra);
  }
  if (!res.ok || !env || env.status !== "OK") {
    throw new ApiError(res.status, (env && env.status === "KO" && env.message) || t("请求失败（{code}）", { code: res.status }));
  }
  return env.data as T;
}

/** 继续原来流程要带上的参数：从哪里跳过来（rd）、原来的请求方法（rm）、OIDC 授权流程（flow、flow_id、subflow）。 */
export interface Flow { rd?: string; rm?: string; flow?: string; flowID?: string; subflow?: string; userCode?: string }

export function readFlow(search: string): Flow {
  const q = new URLSearchParams(search);
  const v = (k: string) => q.get(k) ?? undefined;
  return { rd: v("rd"), rm: v("rm"), flow: v("flow"), flowID: v("flow_id"), subflow: v("subflow"), userCode: v("user_code") };
}

const flowBody = (f: Flow) => ({ targetURL: f.rd, requestMethod: f.rm, flowID: f.flowID, flow: f.flow, subflow: f.subflow, userCode: f.userCode });

type SignIn = { redirect?: string } | undefined;

export const api = {
  portal: () => fetch("/hostower-portal.json", { credentials: "same-origin" }).then((r) => r.json() as Promise<PortalConfig>),
  state: () => call<State>("GET", "/api/state"),
  configuration: () => call<Configuration>("GET", "/api/configuration"),
  userInfo: () => call<UserInfo>("POST", "/api/user/info"),
  setMethod: (method: Method) => call<undefined>("POST", "/api/user/info/2fa_method", { method }),

  firstFactor: (username: string, password: string, keepMeLoggedIn: boolean, f: Flow) =>
    call<SignIn>("POST", "/api/firstfactor", { username, password, keepMeLoggedIn, ...flowBody(f) }),
  reauthenticate: (password: string, f: Flow) => call<SignIn>("POST", "/api/firstfactor/reauthenticate", { password, ...flowBody(f) }),
  passkeyOptions: () => call<{ publicKey: unknown }>("GET", "/api/firstfactor/passkey"),
  passkeySignIn: (response: unknown, keepMeLoggedIn: boolean, f: Flow) =>
    call<SignIn>("POST", "/api/firstfactor/passkey", { response, keepMeLoggedIn, ...flowBody(f) }),

  totpSignIn: (token: string, f: Flow) => call<SignIn>("POST", "/api/secondfactor/totp", { token, ...flowBody(f) }),
  webauthnOptions: () => call<{ publicKey: unknown }>("GET", "/api/secondfactor/webauthn"),
  webauthnSignIn: (response: unknown, f: Flow) => call<SignIn>("POST", "/api/secondfactor/webauthn", { response, ...flowBody(f) }),
  passwordSecondFactor: (password: string, f: Flow) => call<SignIn>("POST", "/api/secondfactor/password", { password, ...flowBody(f) }),

  safeRedirect: (uri: string) => call<{ ok: boolean }>("POST", "/api/checks/safe-redirection", { uri }),
  logout: (targetURL?: string) => call<{ safeTargetURL: boolean } | undefined>("POST", "/api/logout", targetURL ? { targetURL } : {}),

  elevation: () => call<Elevation>("GET", "/api/user/session/elevation"),
  elevationStart: () => call<{ delete_id: string }>("POST", "/api/user/session/elevation"),
  elevationVerify: (otc: string) => call<undefined>("PUT", "/api/user/session/elevation", { otc }),
  elevationCancel: (id: string) => call<undefined>("DELETE", `/api/user/session/elevation/${encodeURIComponent(id)}`),

  totpInfo: () => call<TOTPInfo>("GET", "/api/secondfactor/totp").catch((e) => { if (e instanceof ApiError && e.status === 404) return null; throw e; }),
  totpOptions: () => call<TOTPOptions>("GET", "/api/secondfactor/totp/register"),
  totpSecret: (o: { algorithm: string; length: number; period: number }) => call<{ base32_secret: string; otpauth_url: string }>("PUT", "/api/secondfactor/totp/register", o),
  totpRegister: (token: string) => call<undefined>("POST", "/api/secondfactor/totp/register", { token }),
  totpRegisterCancel: () => call<undefined>("DELETE", "/api/secondfactor/totp/register"),
  totpDelete: () => call<undefined>("DELETE", "/api/secondfactor/totp"),

  credentials: () => call<Credential[] | null>("GET", "/api/secondfactor/webauthn/credentials").then((x) => x ?? []),
  credentialOptions: (description: string) => call<{ publicKey: unknown }>("PUT", "/api/secondfactor/webauthn/credential/register", { description }),
  credentialRegister: (response: unknown) => call<undefined>("POST", "/api/secondfactor/webauthn/credential/register", response),
  credentialDelete: (id: string) => call<undefined>("DELETE", `/api/secondfactor/webauthn/credential/${encodeURIComponent(id)}`),

  consent: (f: Flow) => {
    const q = new URLSearchParams();
    if (f.flowID) q.set("flow_id", f.flowID);
    if (f.userCode) q.set("user_code", f.userCode);
    return call<ConsentInfo>("GET", "/api/oidc/consent?" + q.toString());
  },
  consentDecide: (c: ConsentInfo, accept: boolean, f: Flow) =>
    call<{ redirect_uri?: string }>("POST", "/api/oidc/consent", {
      flow_id: f.flowID, client_id: c.client_id, consent: accept, pre_configure: false, claims: accept ? c.claims ?? [] : undefined, subflow: f.subflow, user_code: f.userCode,
    }),
};

// ---------- Passkey（WebAuthn） ----------

type PKC = typeof PublicKeyCredential & {
  parseCreationOptionsFromJSON?: (o: unknown) => PublicKeyCredentialCreationOptions;
  parseRequestOptionsFromJSON?: (o: unknown) => PublicKeyCredentialRequestOptions;
};

export function passkeySupported(): boolean {
  const P = window.PublicKeyCredential as PKC | undefined;
  return !!P && !!P.parseCreationOptionsFromJSON && !!P.parseRequestOptionsFromJSON;
}

function pkc(): PKC {
  if (!passkeySupported()) throw new ApiError(0, t("这个浏览器不支持 Passkey，请换用较新的浏览器"));
  return window.PublicKeyCredential as PKC;
}

/** 用 Passkey 验证（登录或两步验证）：返回交给服务端的凭据（JSON 对象）。 */
export async function getCredential(options: unknown): Promise<unknown> {
  const publicKey = pkc().parseRequestOptionsFromJSON!(options);
  const cred = await navigator.credentials.get({ publicKey }).catch(() => null);
  if (!cred) throw new ApiError(0, t("Passkey 验证被取消"));
  return (cred as PublicKeyCredential).toJSON();
}

/** 注册一个 Passkey：返回交给服务端的凭据（JSON 对象）。 */
export async function createCredential(options: unknown): Promise<unknown> {
  const publicKey = pkc().parseCreationOptionsFromJSON!(options);
  const cred = await navigator.credentials.create({ publicKey }).catch(() => null);
  if (!cred) throw new ApiError(0, t("Passkey 注册被取消"));
  return (cred as PublicKeyCredential).toJSON();
}

export const errText = (e: unknown) => (e instanceof Error ? e.message : String(e));
