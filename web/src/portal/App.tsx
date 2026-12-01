// 统一登录（Authelia）的登录界面：左边是品牌区，右边是表单（设计稿 B · 分栏）。
// 没登录的人也看得到这些页面，所以登录之前的文字都是中性的：不提背后是什么服务、接了哪些应用。
// 页面和 Authelia 自带界面的路由一一对应：/（登录、两步验证、已登录）、/settings（两步验证的管理）、
// /logout、/consent/openid/decision（OIDC 授权确认）、/consent/completion、/revoke/one-time-code。
// 安全的部分（密码、动态码、Passkey、会话、限速）都由 Authelia 处理，这里只调用它的接口。
import { useCallback, useEffect, useMemo, useRef, useState, type FormEvent, type ReactNode } from "react";
import qrcode from "qrcode-generator";
import { useT } from "../i18n";
import {
  api, ApiError, createCredential, errText, getCredential, passkeySupported, readFlow,
  type ConsentInfo, type Configuration, type Credential, type Elevation, type Flow, type Method, type PortalConfig, type State, type TOTPInfo, type UserInfo,
} from "./api";

// ---------- 路由 ----------

function usePath(): [string, (to: string, replace?: boolean) => void] {
  const [path, setPath] = useState(() => window.location.pathname + window.location.search);
  useEffect(() => {
    const on = () => setPath(window.location.pathname + window.location.search);
    window.addEventListener("popstate", on);
    return () => window.removeEventListener("popstate", on);
  }, []);
  const go = useCallback((to: string, replace = false) => {
    if (replace) window.history.replaceState(null, "", to);
    else window.history.pushState(null, "", to);
    setPath(to);
  }, []);
  return [path, go];
}

/** 只跳到 http(s) 地址：rd 这类参数先经 Authelia 判断是不是本域的安全地址，再交给浏览器。 */
function leave(url: string) {
  if (/^https?:\/\//i.test(url)) window.location.assign(url);
}

// ---------- 外壳 ----------

function Shell({ cfg, children, wide }: { cfg: PortalConfig | null; children: ReactNode; wide?: boolean }) {
  const t = useT();
  const brand = cfg?.brand || window.location.hostname;
  return (
    <div className="pt-shell">
      <aside className="pt-art" aria-hidden="true">
        <div className="pt-orb pt-o1" /><div className="pt-orb pt-o2" /><div className="pt-orb pt-o3" />
        <div className="pt-brand"><i />{brand}</div>
        <div className="pt-big">
          <h1>{t("欢迎回来")}<br /><span>{t("请先验证身份")}</span></h1>
          <p>{t("继续之前，需要确认是你本人。")}</p>
        </div>
        <div />
      </aside>
      <main className="pt-main">
        <div className={"pt-form" + (wide ? " wide" : "")}>
          <div className="pt-mobile-brand"><i />{brand}</div>
          {children}
        </div>
      </main>
    </div>
  );
}

function Notice({ kind = "error", children }: { kind?: "error" | "ok" | "info"; children: ReactNode }) {
  return <div className={"pt-note " + kind} role={kind === "error" ? "alert" : "status"}>{children}</div>;
}

const KeyIcon = () => (
  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
    <circle cx="9" cy="8" r="4" /><path d="M3 20a6 6 0 0 1 9.5-4.9" /><circle cx="17.5" cy="14.5" r="2.5" /><path d="M17.5 17v4M19.5 19.5H17.5" />
  </svg>
);

// ---------- 入口 ----------

export function App() {
  const t = useT();
  const [path, go] = usePath();
  const [cfg, setCfg] = useState<PortalConfig | null>(null);
  const [state, setState] = useState<State | null>(null);
  const [conf, setConf] = useState<Configuration | null>(null);
  const [info, setInfo] = useState<UserInfo | null>(null);
  const [fatal, setFatal] = useState("");
  const pathname = path.split("?")[0];
  const flow = useMemo(() => readFlow(path.includes("?") ? path.slice(path.indexOf("?")) : ""), [path]);

  useEffect(() => { api.portal().then(setCfg).catch(() => setCfg({ enabled: true, brand: "", passkey: false })); }, []);

  const refresh = useCallback(async () => {
    try {
      const s = await api.state();
      setState(s);
      if (s.authentication_level >= 1) {
        const [c, u] = await Promise.all([api.configuration(), api.userInfo()]);
        setConf(c); setInfo(u);
      } else { setConf(null); setInfo(null); }
    } catch (e) { setFatal(errText(e)); }
  }, []);
  useEffect(() => { refresh(); }, [refresh]);
  useEffect(() => {
    const p = pathname;
    document.title = p.startsWith("/settings") ? t("两步验证") : p.startsWith("/logout") ? t("退出登录") : p.startsWith("/consent") ? t("授权") : t("登录");
  }, [pathname, t]);

  // 登录成功：服务端给了下一步的地址（OIDC 授权、原来的页面）就跳过去；否则重新看状态。
  const done = useCallback((res: { redirect?: string } | undefined) => {
    if (res?.redirect) leave(res.redirect);
    else refresh();
  }, [refresh]);

  if (fatal) return <Shell cfg={cfg}><h2>{t("出了点问题")}</h2><Notice>{fatal}</Notice><button className="pt-btn" onClick={() => { setFatal(""); refresh(); }}>{t("重试")}</button></Shell>;
  if (!state) return <Shell cfg={cfg}><div className="pt-loading" aria-label={t("加载中…")} /></Shell>;

  if (pathname.startsWith("/logout")) return <Shell cfg={cfg}><SignOut flow={flow} go={go} /></Shell>;
  if (pathname.startsWith("/revoke/one-time-code")) return <Shell cfg={cfg}><Revoke search={path} go={go} /></Shell>;
  if (pathname.startsWith("/reset-password")) return <Shell cfg={cfg}><h2>{t("重置密码")}</h2><Notice kind="info">{t("这里没有开放自助重置密码。忘记密码时，请联系管理员。")}</Notice><a className="pt-link" href="/">{t("返回登录")}</a></Shell>;
  if (pathname.startsWith("/consent/completion")) return <Shell cfg={cfg}><Completion search={path} /></Shell>;
  if (pathname.startsWith("/consent")) {
    if (state.authentication_level === 0) { go("/" + (path.includes("?") ? path.slice(path.indexOf("?")) : ""), true); return null; }
    return <Shell cfg={cfg}><Consent flow={flow} /></Shell>;
  }
  if (pathname.startsWith("/settings")) {
    if (state.authentication_level === 0) { go("/?rd=" + encodeURIComponent(window.location.origin + "/settings"), true); return null; }
    return <Shell cfg={cfg} wide><Settings state={state} info={info} conf={conf} onChanged={refresh} go={go} /></Shell>;
  }

  // 登录门户：没登录 → 第一步；登录了一步、还要第二步 → 两步验证；够了 → 跳回去或显示已登录。
  const methods = conf?.available_methods ?? [];
  if (state.authentication_level === 0) return <Shell cfg={cfg}><FirstFactor cfg={cfg} flow={flow} onDone={done} /></Shell>;
  const enough = state.authentication_level === 2 || (state.authentication_level === 1 && methods.length === 0);
  if (!enough && info && conf) return <Shell cfg={cfg}><SecondFactor state={state} info={info} conf={conf} flow={flow} onDone={done} go={go} /></Shell>;
  if (!enough) return <Shell cfg={cfg}><div className="pt-loading" /></Shell>;
  return <Shell cfg={cfg}><Authenticated state={state} info={info} flow={flow} go={go} /></Shell>;
}

// ---------- 第一步：Passkey 或用户名密码 ----------

function FirstFactor({ cfg, flow, onDone }: { cfg: PortalConfig | null; flow: Flow; onDone: (r: { redirect?: string } | undefined) => void }) {
  const t = useT();
  const [user, setUser] = useState("");
  const [pass, setPass] = useState("");
  const [show, setShow] = useState(false);
  const [remember, setRemember] = useState(false);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const [caps, setCaps] = useState(false);
  const userRef = useRef<HTMLInputElement>(null);
  useEffect(() => { userRef.current?.focus(); }, []);
  const target = flow.rd ? hostOf(flow.rd) : "";

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (!user.trim() || !pass) { setErr(t("请输入用户名和密码")); return; }
    setBusy(true); setErr("");
    try { onDone(await api.firstFactor(user.trim(), pass, remember, flow)); }
    catch (e) { setErr(e instanceof ApiError && !e.limited && e.status !== 0 ? t("用户名或密码不对") : errText(e)); setPass(""); }
    finally { setBusy(false); }
  };
  const passkey = async () => {
    setBusy(true); setErr("");
    try {
      const o = await api.passkeyOptions();
      const cred = await getCredential(o.publicKey);
      onDone(await api.passkeySignIn(cred, remember, flow));
    } catch (e) { setErr(e instanceof ApiError && e.status >= 400 && !e.limited ? t("Passkey 登录失败：这个 Passkey 可能没有在这里注册过") : errText(e)); }
    finally { setBusy(false); }
  };

  return (
    <>
      <h2>{t("登录")}</h2>
      <p className="pt-sub">{target ? t("登录后继续前往 {host}", { host: target }) : t("用你的账号继续")}</p>
      {err && <Notice>{err}</Notice>}
      {cfg?.passkey && passkeySupported() && (
        <>
          <button type="button" className="pt-btn dark" onClick={passkey} disabled={busy}><KeyIcon />{t("用 Passkey 登录")}</button>
          <div className="pt-or">{t("或用密码")}</div>
        </>
      )}
      <form onSubmit={submit} noValidate>
        <label htmlFor="pt-user">{t("用户名")}</label>
        <input id="pt-user" ref={userRef} className="pt-in" autoComplete="username webauthn" autoCapitalize="none" spellCheck={false}
          value={user} onChange={(e) => setUser(e.target.value)} disabled={busy} />
        <label htmlFor="pt-pass">{t("密码")}</label>
        <div className="pt-pass">
          <input id="pt-pass" className="pt-in" type={show ? "text" : "password"} autoComplete="current-password" value={pass}
            onChange={(e) => setPass(e.target.value)} onKeyUp={(e) => setCaps(e.getModifierState("CapsLock"))} disabled={busy} />
          <button type="button" className="pt-eye" aria-label={show ? t("隐藏密码") : t("显示密码")} onClick={() => setShow(!show)}>{show ? t("隐藏") : t("显示")}</button>
        </div>
        {caps && <div className="pt-hint warn">{t("大写锁定已打开")}</div>}
        <label className="pt-check"><input type="checkbox" checked={remember} onChange={(e) => setRemember(e.target.checked)} />{t("在这台设备上保持登录")}</label>
        <button type="submit" className="pt-btn primary" disabled={busy}>{busy ? t("正在登录…") : t("继续")}</button>
      </form>
    </>
  );
}

function hostOf(u: string): string {
  try { return new URL(u).host; } catch { return ""; }
}

// ---------- 第二步：动态码或 Passkey（只用 Passkey 登录时要补输密码） ----------

function SecondFactor({ state, info, conf, flow, onDone, go }: {
  state: State; info: UserInfo; conf: Configuration; flow: Flow; onDone: (r: { redirect?: string } | undefined) => void; go: (to: string) => void;
}) {
  const t = useT();
  const has = { totp: info.has_totp && conf.available_methods.includes("totp"), webauthn: info.has_webauthn && conf.available_methods.includes("webauthn") };
  const initial: Method = has[info.method as "totp" | "webauthn"] ? info.method : has.totp ? "totp" : "webauthn";
  const [method, setMethod] = useState<Method>(initial);
  const pick = (m: Method) => { setMethod(m); api.setMethod(m).catch(() => {}); };

  if (!state.factor_knowledge) return <PasswordStep state={state} flow={flow} onDone={onDone} />;
  if (!has.totp && !has.webauthn) {
    return (
      <>
        <h2>{t("还没有两步验证")}</h2>
        <p className="pt-sub">{t("这里要求两步验证，而 {user} 还没有绑定动态码或 Passkey。先绑定一个，再回来继续。", { user: info.display_name || state.username })}</p>
        <button className="pt-btn primary" onClick={() => go("/settings")}>{t("去绑定")}</button>
        <SignOutLink go={go} />
      </>
    );
  }
  return (
    <>
      <h2>{t("两步验证")}</h2>
      <p className="pt-sub">{t("你好，{user}。再验证一步就好。", { user: info.display_name || state.username })}</p>
      {has.totp && has.webauthn && (
        <div className="pt-seg" role="tablist">
          <button role="tab" aria-selected={method === "totp"} className={method === "totp" ? "on" : ""} onClick={() => pick("totp")}>{t("动态码")}</button>
          <button role="tab" aria-selected={method === "webauthn"} className={method === "webauthn" ? "on" : ""} onClick={() => pick("webauthn")}>Passkey</button>
        </div>
      )}
      {method === "totp" ? <TOTPStep flow={flow} onDone={onDone} /> : <WebAuthnStep flow={flow} onDone={onDone} />}
      <SignOutLink go={go} />
    </>
  );
}

function SignOutLink({ go }: { go: (to: string) => void }) {
  const t = useT();
  return <p className="pt-meta"><button className="pt-link" onClick={() => go("/logout")}>{t("换一个账号")}</button></p>;
}

/** 6 位数字的输入：每格一位，粘贴整串也行，输满自动提交。 */
function OTPInput({ length = 6, disabled, onComplete }: { length?: number; disabled?: boolean; onComplete: (code: string) => void }) {
  const t = useT();
  const [v, setV] = useState("");
  const ref = useRef<HTMLInputElement>(null);
  useEffect(() => { ref.current?.focus(); }, []);
  useEffect(() => { if (disabled) setV(""); }, [disabled]);
  const set = (raw: string) => {
    const d = raw.replace(/\D/g, "").slice(0, length);
    setV(d);
    if (d.length === length) onComplete(d);
  };
  return (
    <div className="pt-otp" onClick={() => ref.current?.focus()}>
      <input ref={ref} className="pt-otp-real" inputMode="numeric" autoComplete="one-time-code" aria-label={t("6 位动态码")}
        value={v} maxLength={length} disabled={disabled} onChange={(e) => set(e.target.value)} />
      {Array.from({ length }, (_, i) => <span key={i} className={i === v.length ? "f" : ""} aria-hidden="true">{v[i] ?? ""}</span>)}
    </div>
  );
}

function TOTPStep({ flow, onDone }: { flow: Flow; onDone: (r: { redirect?: string } | undefined) => void }) {
  const t = useT();
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const submit = async (code: string) => {
    setBusy(true); setErr("");
    try { onDone(await api.totpSignIn(code, flow)); }
    catch (e) { setErr(e instanceof ApiError && !e.limited && e.status !== 0 ? t("动态码不对或已过期，请看验证器里最新的那一个") : errText(e)); }
    finally { setBusy(false); }
  };
  return (
    <>
      <p className="pt-label">{t("输入验证器 App 里的 6 位数字")}</p>
      <OTPInput disabled={busy} onComplete={submit} />
      {err && <Notice>{err}</Notice>}
    </>
  );
}

function WebAuthnStep({ flow, onDone }: { flow: Flow; onDone: (r: { redirect?: string } | undefined) => void }) {
  const t = useT();
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const run = useCallback(async () => {
    setBusy(true); setErr("");
    try {
      const o = await api.webauthnOptions();
      onDone(await api.webauthnSignIn(await getCredential(o.publicKey), flow));
    } catch (e) { setErr(errText(e)); }
    finally { setBusy(false); }
  }, [flow, onDone]);
  return (
    <>
      <p className="pt-label">{t("用这台设备上的 Passkey 确认是你本人")}</p>
      <button className="pt-btn dark" onClick={run} disabled={busy}><KeyIcon />{busy ? t("等待 Passkey…") : t("用 Passkey 验证")}</button>
      {err && <Notice>{err}</Notice>}
    </>
  );
}

function PasswordStep({ state, flow, onDone }: { state: State; flow: Flow; onDone: (r: { redirect?: string } | undefined) => void }) {
  const t = useT();
  const [pass, setPass] = useState("");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true); setErr("");
    try { onDone(await api.passwordSecondFactor(pass, flow)); }
    catch (e) { setErr(e instanceof ApiError && !e.limited && e.status !== 0 ? t("密码不对") : errText(e)); setPass(""); }
    finally { setBusy(false); }
  };
  return (
    <>
      <h2>{t("再输一次密码")}</h2>
      <p className="pt-sub">{t("你用 Passkey 登录了 {user}。这里要求两步验证，请再输入密码。", { user: state.username })}</p>
      {err && <Notice>{err}</Notice>}
      <form onSubmit={submit}>
        <label htmlFor="pt-pass2">{t("密码")}</label>
        <input id="pt-pass2" className="pt-in" type="password" autoComplete="current-password" autoFocus value={pass} onChange={(e) => setPass(e.target.value)} disabled={busy} />
        <button type="submit" className="pt-btn primary" disabled={busy || !pass}>{t("继续")}</button>
      </form>
    </>
  );
}

// ---------- 已登录 ----------

function Authenticated({ state, info, flow, go }: { state: State; info: UserInfo | null; flow: Flow; go: (to: string) => void }) {
  const t = useT();
  const [err, setErr] = useState("");
  const [checking, setChecking] = useState(!!flow.rd);
  useEffect(() => {
    if (!flow.rd) return;
    api.safeRedirect(flow.rd).then((r) => {
      if (r.ok) leave(flow.rd!);
      else { setErr(t("要跳去的地址不在允许的范围内，没有跳转。")); setChecking(false); }
    }).catch((e) => { setErr(errText(e)); setChecking(false); });
  }, [flow.rd, t]);
  if (checking) return <><h2>{t("登录成功")}</h2><p className="pt-sub">{t("正在跳转…")}</p><div className="pt-loading" /></>;
  return (
    <>
      <div className="pt-avatar" aria-hidden="true">{(info?.display_name || state.username || "?").slice(0, 1).toUpperCase()}</div>
      <h2>{t("已登录")}</h2>
      <p className="pt-sub">{t("你已经以 {user} 的身份登录。可以回到原来的页面，或者关闭这个页面。", { user: info?.display_name || state.username })}</p>
      {err && <Notice>{err}</Notice>}
      <button className="pt-btn dark" onClick={() => go("/settings")}>{t("管理两步验证")}</button>
      <button className="pt-btn" onClick={() => go("/logout")}>{t("退出登录")}</button>
    </>
  );
}

// ---------- 退出、撤销验证码、OIDC ----------

function SignOut({ flow, go }: { flow: Flow; go: (to: string) => void }) {
  const t = useT();
  const [msg, setMsg] = useState("");
  useEffect(() => {
    api.logout(flow.rd).then((r) => {
      if (flow.rd && r?.safeTargetURL) leave(flow.rd);
      else setMsg(t("已退出登录。"));
    }).catch((e) => setMsg(errText(e)));
  }, [flow.rd, t]);
  return (
    <>
      <h2>{t("退出登录")}</h2>
      {msg ? <Notice kind="ok">{msg}</Notice> : <div className="pt-loading" />}
      <button className="pt-btn primary" onClick={() => go("/")}>{t("重新登录")}</button>
    </>
  );
}

function Revoke({ search, go }: { search: string; go: (to: string) => void }) {
  const t = useT();
  const id = new URLSearchParams(search.includes("?") ? search.slice(search.indexOf("?")) : "").get("id");
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);
  useEffect(() => {
    if (!id) { setMsg({ ok: false, text: t("链接里没有验证码的编号。") }); return; }
    api.elevationCancel(id).then(() => setMsg({ ok: true, text: t("这个一次性验证码已经作废。") }))
      .catch(() => setMsg({ ok: false, text: t("作废失败：验证码可能已经用过或过期了。") }));
  }, [id, t]);
  return (
    <>
      <h2>{t("作废一次性验证码")}</h2>
      {msg ? <Notice kind={msg.ok ? "ok" : "error"}>{msg.text}</Notice> : <div className="pt-loading" />}
      <button className="pt-btn" onClick={() => go("/")}>{t("返回")}</button>
    </>
  );
}

function Consent({ flow }: { flow: Flow }) {
  const t = useT();
  const [c, setC] = useState<ConsentInfo | null>(null);
  const [err, setErr] = useState("");
  const [pass, setPass] = useState("");
  const [needPass, setNeedPass] = useState(false);
  const [busy, setBusy] = useState(false);
  useEffect(() => { api.consent(flow).then(setC).catch((e) => setErr(errText(e))); }, [flow]);
  const decide = async (accept: boolean) => {
    if (!c) return;
    if (accept && c.require_login && !needPass) { setNeedPass(true); return; }
    setBusy(true); setErr("");
    try {
      let cur = c;
      if (accept && c.require_login) {
        await api.reauthenticate(pass, flow);
        cur = await api.consent(flow);
        if (cur.require_login) throw new Error(t("没能确认你的身份"));
      }
      const r = await api.consentDecide(cur, accept, flow);
      if (r.redirect_uri) leave(r.redirect_uri);
      else setErr(t("没有拿到要跳转的地址"));
    } catch (e) { setErr(errText(e)); }
    finally { setBusy(false); }
  };
  if (!c) return err ? <><h2>{t("授权")}</h2><Notice>{err}</Notice></> : <div className="pt-loading" />;
  return (
    <>
      <h2>{t("授权 {app}", { app: c.client_description || c.client_id })}</h2>
      <p className="pt-sub">{t("这个应用请求用你的账号登录，并读取下面这些信息：")}</p>
      <ul className="pt-scopes">{c.scopes.map((s) => <li key={s}>{scopeText(t, s)}</li>)}</ul>
      {err && <Notice>{err}</Notice>}
      {needPass && (
        <>
          <label htmlFor="pt-repass">{t("请再输入一次密码确认")}</label>
          <input id="pt-repass" className="pt-in" type="password" autoComplete="current-password" autoFocus value={pass} onChange={(e) => setPass(e.target.value)} />
        </>
      )}
      <button className="pt-btn primary" onClick={() => decide(true)} disabled={busy || (needPass && !pass)}>{t("同意")}</button>
      <button className="pt-btn" onClick={() => decide(false)} disabled={busy}>{t("拒绝")}</button>
    </>
  );
}

function scopeText(t: (k: string) => string, s: string): string {
  switch (s) {
    case "openid": return t("你的唯一标识");
    case "profile": return t("你的名字和用户名");
    case "email": return t("你的邮箱");
    case "groups": return t("你所在的分组");
    case "offline_access": return t("在你离开后继续访问");
    default: return s;
  }
}

function Completion({ search }: { search: string }) {
  const t = useT();
  const q = new URLSearchParams(search.includes("?") ? search.slice(search.indexOf("?")) : "");
  const ok = q.get("decision") === "accepted";
  return (
    <>
      <h2>{ok ? t("已授权") : t("已拒绝")}</h2>
      <Notice kind={ok ? "ok" : "info"}>{ok ? t("可以回到原来的设备或应用继续了。") : t("这次授权已经拒绝，可以关闭这个页面。")}</Notice>
    </>
  );
}

// ---------- 设置：动态码和 Passkey ----------

type Dialog = { kind: "totp-add" } | { kind: "totp-del" } | { kind: "pk-add" } | { kind: "pk-del"; cred: Credential };

function Settings({ state, info, conf, onChanged, go }: {
  state: State; info: UserInfo | null; conf: Configuration | null; onChanged: () => void; go: (to: string) => void;
}) {
  const t = useT();
  const [totp, setTotp] = useState<TOTPInfo | null | undefined>(undefined);
  const [creds, setCreds] = useState<Credential[] | null>(null);
  const [err, setErr] = useState("");
  const [ok, setOk] = useState("");
  const [pending, setPending] = useState<Dialog | null>(null);
  const [active, setActive] = useState<Dialog | null>(null);
  const load = useCallback(() => {
    api.totpInfo().then(setTotp).catch((e) => setErr(errText(e)));
    api.credentials().then(setCreds).catch((e) => setErr(errText(e)));
  }, []);
  useEffect(() => { load(); }, [load]);
  const finished = (msg: string) => { setActive(null); setPending(null); setOk(msg); load(); onChanged(); };
  const methods = conf?.available_methods ?? [];

  return (
    <>
      <div className="pt-row"><h2 className="grow">{t("两步验证")}</h2><button className="pt-link" onClick={() => go("/")}>{t("返回")}</button></div>
      <p className="pt-sub">{t("{user} 的动态码和 Passkey。绑定或删除之前要先验证一次身份。", { user: info?.display_name || state.username })}</p>
      {err && <Notice>{err}</Notice>}
      {ok && <Notice kind="ok">{ok}</Notice>}

      {methods.includes("totp") && (
        <section className="pt-card">
          <div className="pt-row">
            <div className="grow">
              <b>{t("动态码")}</b>
              <div className="pt-hint">{totp === undefined ? t("读取中…") : totp ? t("已绑定，{date} 添加", { date: day(totp.created_at) }) : t("还没有绑定。用手机上的验证器 App（Google Authenticator、1Password 等）生成 6 位数字。")}</div>
            </div>
            {totp === null && <button className="pt-btn sm primary" onClick={() => { setOk(""); setPending({ kind: "totp-add" }); }}>{t("绑定")}</button>}
            {totp && <button className="pt-btn sm" onClick={() => { setOk(""); setPending({ kind: "totp-del" }); }}>{t("删除")}</button>}
          </div>
        </section>
      )}

      {methods.includes("webauthn") && (
        <section className="pt-card">
          <div className="pt-row">
            <div className="grow"><b>Passkey</b><div className="pt-hint">{t("用指纹、面容或设备密码登录，比密码和动态码更难被钓鱼。")}</div></div>
            <button className="pt-btn sm primary" disabled={!passkeySupported()} onClick={() => { setOk(""); setPending({ kind: "pk-add" }); }}>{t("添加")}</button>
          </div>
          {creds && creds.length > 0 && (
            <ul className="pt-creds">
              {creds.map((c) => (
                <li key={c.id}>
                  <KeyIcon />
                  <div className="grow"><b>{c.description || "Passkey"}</b><div className="pt-hint">{t("{date} 添加", { date: day(c.created_at) })}{c.last_used_at ? " · " + t("最近使用 {date}", { date: day(c.last_used_at) }) : ""}</div></div>
                  <button className="pt-btn sm" onClick={() => { setOk(""); setPending({ kind: "pk-del", cred: c }); }}>{t("删除")}</button>
                </li>
              ))}
            </ul>
          )}
          {creds && creds.length === 0 && <div className="pt-hint">{t("还没有 Passkey。")}</div>}
        </section>
      )}

      {pending && !active && <Verify info={info} conf={conf} onCancel={() => setPending(null)} onDone={() => setActive(pending)} />}
      {active?.kind === "totp-add" && <TOTPRegister onCancel={() => { setActive(null); setPending(null); }} onDone={() => finished(t("动态码已绑定。"))} />}
      {active?.kind === "totp-del" && (
        <Confirm title={t("删除动态码？")} text={t("删除后不能再用动态码登录。如果没有 Passkey，需要两步验证的站点会进不去。")}
          onCancel={() => { setActive(null); setPending(null); }}
          onConfirm={async () => { await api.totpDelete(); finished(t("动态码已删除。")); }} />
      )}
      {active?.kind === "pk-add" && <PasskeyRegister onCancel={() => { setActive(null); setPending(null); }} onDone={() => finished(t("Passkey 已添加。"))} />}
      {active?.kind === "pk-del" && (
        <Confirm title={t("删除 Passkey {name}？", { name: active.cred.description || "Passkey" })} text={t("删除后这个 Passkey 不能再用来登录。设备上保存的那一份可以在系统设置里另外删掉。")}
          onCancel={() => { setActive(null); setPending(null); }}
          onConfirm={async () => { await api.credentialDelete(active.cred.id); finished(t("Passkey 已删除。")); }} />
      )}
    </>
  );
}

function day(s: string) {
  const d = new Date(s);
  return Number.isNaN(d.getTime()) ? s : d.toLocaleDateString();
}

/** 改动两步验证之前的身份验证：已经验证过就直接通过；要求两步的先用动态码或 Passkey；最后用一次性验证码。 */
function Verify({ info, conf, onCancel, onDone }: { info: UserInfo | null; conf: Configuration | null; onCancel: () => void; onDone: () => void }) {
  const t = useT();
  const [el, setEl] = useState<Elevation | null>(null);
  const [stage, setStage] = useState<"check" | "second" | "code">("check");
  const [delId, setDelId] = useState("");
  const [code, setCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const startCode = useCallback(async () => {
    setStage("code"); setErr("");
    try { setDelId((await api.elevationStart()).delete_id); } catch (e) { setErr(errText(e)); }
  }, []);
  const check = useCallback(async (afterSecond = false) => {
    try {
      const e = await api.elevation();
      setEl(e);
      if (e.elevated || e.skip_second_factor) { onDone(); return; }
      const canSecond = !!info && ((info.has_totp && conf?.available_methods.includes("totp")) || (info.has_webauthn && conf?.available_methods.includes("webauthn")));
      if (e.require_second_factor && canSecond && !afterSecond) setStage("second");
      else startCode();
    } catch (e) { setErr(errText(e)); }
  }, [info, conf, onDone, startCode]);
  useEffect(() => { check(); }, [check]);
  const cancel = () => { if (delId) api.elevationCancel(delId).catch(() => {}); onCancel(); };
  const verify = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true); setErr("");
    try { await api.elevationVerify(code.trim()); onDone(); }
    catch { setErr(t("验证码不对，或者已经过期了")); }
    finally { setBusy(false); }
  };
  return (
    <Modal title={t("先验证身份")} onClose={cancel}>
      {stage === "check" && !err && <div className="pt-loading" />}
      {stage === "second" && el && (
        <>
          <p className="pt-sub">{t("先用两步验证确认是你本人。")}</p>
          {info?.has_totp ? <TOTPStep flow={{}} onDone={() => check(true)} /> : <WebAuthnStep flow={{}} onDone={() => check(true)} />}
          {el.can_skip_second_factor && <button className="pt-link" onClick={startCode}>{t("改用一次性验证码")}</button>}
        </>
      )}
      {stage === "code" && (
        <form onSubmit={verify}>
          <p className="pt-sub">{t("已经发出一个一次性验证码，请把收到的验证码填在下面。")}</p>
          <label htmlFor="pt-otc">{t("一次性验证码")}</label>
          <input id="pt-otc" className="pt-in mono" autoComplete="one-time-code" autoFocus value={code} onChange={(e) => setCode(e.target.value)} disabled={busy || !delId} />
          <div className="pt-actions">
            <button type="button" className="pt-btn" onClick={cancel}>{t("取消")}</button>
            <button type="submit" className="pt-btn primary" disabled={busy || !code.trim()}>{t("验证")}</button>
          </div>
        </form>
      )}
      {err && <Notice>{err}</Notice>}
    </Modal>
  );
}

function TOTPRegister({ onCancel, onDone }: { onCancel: () => void; onDone: () => void }) {
  const t = useT();
  const [secret, setSecret] = useState<{ base32_secret: string; otpauth_url: string } | null>(null);
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    api.totpOptions().then((o) => api.totpSecret({ algorithm: o.algorithm, length: o.length, period: o.period })).then(setSecret).catch((e) => setErr(errText(e)));
  }, []);
  const cancel = () => { api.totpRegisterCancel().catch(() => {}); onCancel(); };
  const submit = async (code: string) => {
    setBusy(true); setErr("");
    try { await api.totpRegister(code); onDone(); }
    catch (e) { setErr(e instanceof ApiError && !e.limited ? t("动态码不对，请看验证器里最新的那一个再试") : errText(e)); }
    finally { setBusy(false); }
  };
  return (
    <Modal title={t("绑定动态码")} onClose={cancel}>
      {!secret && !err && <div className="pt-loading" />}
      {secret && (
        <>
          <p className="pt-sub">{t("用验证器 App 扫描二维码，再输入它显示的 6 位数字。")}</p>
          <div className="pt-qr"><QR text={secret.otpauth_url} /></div>
          <details className="pt-secret"><summary>{t("扫不了？手动输入密钥")}</summary><code>{secret.base32_secret}</code></details>
          <OTPInput disabled={busy} onComplete={submit} />
        </>
      )}
      {err && <Notice>{err}</Notice>}
    </Modal>
  );
}

function PasskeyRegister({ onCancel, onDone }: { onCancel: () => void; onDone: () => void }) {
  const t = useT();
  const [name, setName] = useState(() => guessDevice());
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true); setErr("");
    try {
      const o = await api.credentialOptions(name.trim() || "Passkey");
      await api.credentialRegister(await createCredential(o.publicKey));
      onDone();
    } catch (e) { setErr(errText(e)); }
    finally { setBusy(false); }
  };
  return (
    <Modal title={t("添加 Passkey")} onClose={onCancel}>
      <form onSubmit={submit}>
        <label htmlFor="pt-pkname">{t("给它起个名字")}</label>
        <input id="pt-pkname" className="pt-in" maxLength={30} value={name} onChange={(e) => setName(e.target.value)} disabled={busy} />
        <div className="pt-hint">{t("方便以后认出是哪台设备，比如“工作电脑”。")}</div>
        <div className="pt-actions">
          <button type="button" className="pt-btn" onClick={onCancel}>{t("取消")}</button>
          <button type="submit" className="pt-btn primary" disabled={busy}>{busy ? t("等待 Passkey…") : t("继续")}</button>
        </div>
      </form>
      {err && <Notice>{err}</Notice>}
    </Modal>
  );
}

function guessDevice() {
  const ua = navigator.userAgent;
  if (/iPhone/.test(ua)) return "iPhone";
  if (/iPad/.test(ua)) return "iPad";
  if (/Android/.test(ua)) return "Android";
  if (/Mac OS X/.test(ua)) return "Mac";
  if (/Windows/.test(ua)) return "Windows";
  return "Passkey";
}

function Confirm({ title, text, onCancel, onConfirm }: { title: string; text: string; onCancel: () => void; onConfirm: () => Promise<void> }) {
  const t = useT();
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const go = async () => { setBusy(true); setErr(""); try { await onConfirm(); } catch (e) { setErr(errText(e)); setBusy(false); } };
  return (
    <Modal title={title} onClose={onCancel}>
      <p className="pt-sub">{text}</p>
      {err && <Notice>{err}</Notice>}
      <div className="pt-actions">
        <button className="pt-btn" onClick={onCancel} disabled={busy}>{t("取消")}</button>
        <button className="pt-btn danger" onClick={go} disabled={busy}>{t("删除")}</button>
      </div>
    </Modal>
  );
}

function Modal({ title, onClose, children }: { title: string; onClose: () => void; children: ReactNode }) {
  const t = useT();
  useEffect(() => {
    const k = (e: KeyboardEvent) => { if (e.key === "Escape") onClose(); };
    window.addEventListener("keydown", k);
    return () => window.removeEventListener("keydown", k);
  }, [onClose]);
  return (
    <div className="pt-overlay" onMouseDown={(e) => { if (e.target === e.currentTarget) onClose(); }}>
      <div className="pt-modal" role="dialog" aria-modal="true" aria-label={title}>
        <div className="pt-row"><h3 className="grow">{title}</h3><button className="pt-x" aria-label={t("关闭")} onClick={onClose}>×</button></div>
        {children}
      </div>
    </div>
  );
}

/** 二维码：用库算出模块，自己画成 SVG（不用 innerHTML）。 */
function QR({ text, size = 176 }: { text: string; size?: number }) {
  const cells = useMemo(() => {
    const q = qrcode(0, "M");
    q.addData(text);
    q.make();
    const n = q.getModuleCount();
    const out: string[] = [];
    for (let r = 0; r < n; r++) for (let c = 0; c < n; c++) if (q.isDark(r, c)) out.push(`M${c + 2},${r + 2}h1v1h-1z`);
    return { n: n + 4, d: out.join("") };
  }, [text]);
  return (
    <svg width={size} height={size} viewBox={`0 0 ${cells.n} ${cells.n}`} role="img" aria-label="QR" shapeRendering="crispEdges">
      <rect width={cells.n} height={cells.n} fill="#fff" />
      <path d={cells.d} fill="#000" />
    </svg>
  );
}
