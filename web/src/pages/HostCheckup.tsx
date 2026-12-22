// 主机页的“安全体检”：逐项给结论、一句话原因，和能处理它的地方的链接。检查全部只读；总览上只提示要紧的几项。
import { useCallback, useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { CircleCheck, CircleHelp, RefreshCw, ShieldAlert, TriangleAlert } from "lucide-react";
import { api, type CheckItem, type Checkup } from "../api";
import { cached, remember } from "../cache";
import { useT } from "../i18n";
import { onHost, useRequestFinished } from "../store";
import { ago } from "../ui";

type T = ReturnType<typeof useT>;

/** 每一项叫什么。 */
export function checkTitle(t: T, key: string): string {
  return ({
    "ssh-password": t("SSH 密码登录"), "root-login": t("root 登录"), "empty-password": t("没有密码的账号"), firewall: t("防火墙"), fail2ban: "Fail2ban",
    ports: t("对外的端口"), docker: t("Docker 发布的端口"), updates: t("安全更新"), reboot: t("要不要重启"),
  } as Record<string, string>)[key] ?? key;
}

/** 结论的原因：服务端只给代号，文字在这里。 */
export function checkText(t: T, i: CheckItem): string {
  const a = i.args ?? {};
  switch (`${i.key}/${i.why}`) {
    case "ssh-password/key-only": return t("SSH 只认密钥，猜密码进不来");
    case "ssh-password/open": return Number(a.n) > 0
      ? t("SSH 接受密码登录，也没有 Fail2ban 挡着，谁都可以一直猜。登录日志里已经有 {n} 条失败记录", { n: a.n })
      : t("SSH 接受密码登录，也没有 Fail2ban 挡着，谁都可以一直猜");
    case "ssh-password/guarded": return t("SSH 接受密码登录。Fail2ban 会封掉反复失败的地址，但弱密码还是可能被猜中");
    case "ssh-password/private": return t("SSH 接受密码登录。这台主机看起来不在公网上，风险小一些");
    case "root-login/password": return t("root 能用密码登录，猜中一个密码就拿到整台主机");
    case "root-login/key-only": return t("root 不能用密码登录");
    case "root-login/no": return t("root 不能从 SSH 登录");
    case "empty-password/ssh": return t("{users} 没有密码，而且 SSH 允许空密码：谁都能直接登录", a);
    case "empty-password/local": return t("{users} 没有密码：能在这台主机上运行命令的人都能切换过去", a);
    case "empty-password/none": return t("能登录的账号都设了密码，或者锁住了密码");
    case "empty-password/unreadable": return t("要 root 才能查其他账号的密码状态");
    case "firewall/on": return t("{tool} 在运行", a);
    case "firewall/off": return t("没有启用 ufw 或 firewalld。如果云厂商的安全组或你自己写的规则在挡，可以不管");
    case "firewall/conflict": return t("ufw 和 firewalld 同时启用了，规则会互相打架，留一个就好");
    case "firewall/unreadable": return t("登录账号读不到防火墙的状态");
    case "fail2ban/active": return t("在运行，会封掉反复登录失败的地址");
    case "fail2ban/not-needed": return t("SSH 只认密钥，没有它也没关系");
    case "fail2ban/no-sshd": return t("在运行，但没有管 SSH 登录");
    case "fail2ban/stopped": return t("装了，但没有在运行");
    case "fail2ban/none": return t("没有装。它会封掉反复登录失败的地址");
    case "ports/service": return t("{risky} 对外开着，这类服务不该直接放在公网上。全部对外的端口：{ports}", a);
    case "ports/open": return t("主机上的程序对外开着 {ports}", a);
    case "ports/none": return t("主机上的程序没有对外开着的端口");
    case "ports/unreadable": return t("没有读到监听的端口（可能没有 ss 命令）");
    case "docker/service": return t("容器把 {risky} 发布到了所有地址，防火墙挡不住。改成绑定 127.0.0.1", a);
    case "docker/bypass": return t("{ports} 在防火墙里没有放行，但 Docker 会绕过防火墙，外面仍然连得上。不想公开的改成绑定 127.0.0.1", a);
    case "docker/open": return t("容器发布到所有地址的端口：{ports}", a);
    case "docker/none": return t("没有容器把端口发布到所有地址");
    case "docker/unreadable": return t("登录账号用不了 Docker，没法查");
    case "updates/security": return t("有 {security} 个安全更新没装（一共 {n} 个可以升级）", a);
    case "updates/unsorted": return t("有 {n} 个软件包可以升级，这个系统分不出哪些是安全更新", a);
    case "updates/stale": return t("软件源信息已经 {days} 天没更新，看不出有没有新的安全更新", a);
    case "updates/normal": return t("没有待装的安全更新（另有 {n} 个普通更新）", a);
    case "updates/none": return t("没有待装的更新");
    case "updates/no-lists": return t("软件源信息还没下载过，看不出有没有更新");
    case "updates/pm": return t("不认识这台主机的包管理器，没法查");
    case "reboot/required": return t("有更新要重启才生效");
    case "reboot/kernel": return t("装了新内核 {installed}，还在用旧的 {running}，重启才生效", a);
    case "reboot/no": return t("不用重启");
    case "reboot/unreadable": return t("这个系统不会留下“要重启”的标记，没法判断");
    case "ssh-password/unreadable": case "root-login/unreadable": return t("读不到 sshd 生效的配置（要免密 sudo），没法判断");
    default: return i.why;
  }
}

/** 到哪去处理；没问题的不给。 */
function fixLink(t: T, host: string, i: CheckItem): { to: string; label: string; title?: string } | null {
  if (i.level === "ok") return null;
  const page = `/hosts/${encodeURIComponent(host)}`;
  if (i.fix) {
    return { to: `/run?hosts=${encodeURIComponent(host)}&command=${encodeURIComponent(i.fix)}`,
      label: i.key === "ssh-password" ? t("关掉密码登录") : i.key === "root-login" ? t("root 只许用密钥") : t("锁住这些账号"),
      title: t("打开“执行”页，命令已经填好，看过再提交") };
  }
  switch (i.key) {
    case "firewall": return { to: `${page}?tab=network`, label: t("去设置") };
    case "fail2ban": return { to: `${page}?tab=network#fail2ban`, label: i.why === "none" ? t("去安装") : t("去看看") };
    case "ports": return i.why === "unreadable" ? null : { to: `${page}?tab=network`, label: t("去看看") };
    case "docker": return { to: `/containers?host=${encodeURIComponent(host)}`, label: t("去看看") };
    case "updates": return i.why === "pm" ? null : { to: page, label: t("去升级") };
    case "reboot": return i.level === "warn" ? { to: page, label: t("去重启") } : null;
    default: return null;
  }
}

const icons = { crit: ShieldAlert, warn: TriangleAlert, unknown: CircleHelp, ok: CircleCheck };

export function CheckupCard({ host, online }: { host: string; online: boolean }) {
  const t = useT();
  const [data, setData] = useState<Checkup | undefined>(() => cached<Checkup>("checkup:" + host));
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const load = useCallback(() => {
    setBusy(true);
    api.hostCheckup(host).then((d) => { setData(remember("checkup:" + host, d)); setErr(""); }).catch((e) => setErr(e.message)).finally(() => setBusy(false));
  }, [host]);
  useEffect(() => { if (online) load(); }, [online, load]);
  useRequestFinished(load, onHost(host));

  const labels = { crit: t("要紧"), warn: t("建议处理"), unknown: t("没查到"), ok: t("没问题") };
  const n = (l: CheckItem["level"]) => data?.items.filter((i) => i.level === l).length ?? 0;
  return (
    <div className="card">
      <div className="card-head">
        <h2>{t("安全体检")}</h2>
        {data && <span className="muted ellipsis">{n("crit") + n("warn") === 0 ? t("没有要处理的") : [n("crit") && t("{n} 项要紧", { n: n("crit") }), n("warn") && t("{n} 项建议处理", { n: n("warn") })].filter(Boolean).join(" · ")}</span>}
        <span className="grow" />
        {data && <span className="muted hide-sm">{ago(data.at * 1000)}</span>}
        <button className="btn ghost icon" disabled={busy || !online} onClick={load} title={t("重新检查")} aria-label={t("重新检查")}><RefreshCw className={busy ? "spin" : ""} /></button>
      </div>
      {err && <div className="card-body"><div className="note crit"><TriangleAlert /><span>{err}</span></div></div>}
      {!data ? !err && <div className="empty sm"><span>{online ? t("正在检查…") : t("主机离线，查不了")}</span></div> : (
        <ul className="chk-list">
          {data.items.map((i) => {
            const Icon = icons[i.level], link = fixLink(t, host, i);
            return (
              <li key={i.key} className="chk-row">
                <span className={"badge " + (i.level === "unknown" ? "neutral" : i.level)}><Icon />{labels[i.level]}</span>
                <div className="chk-main">
                  <b>{checkTitle(t, i.key)}</b>
                  <span className="dim">{checkText(t, i)}</span>
                  {i.key === "ssh-password" && i.fix && <span className="muted">{t("关掉前先确认你自己能用密钥登录。面板连这台主机不用密码，不受影响")}</span>}
                </div>
                {link && <Link className="btn sm" to={link.to} title={link.title}>{link.label}</Link>}
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}
