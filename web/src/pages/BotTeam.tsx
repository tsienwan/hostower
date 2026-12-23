// 助手团队页上的智能体：每个一张卡片（头像、名字、介绍、在哪个 Hermes 里），点开就聊；还没建过时是一段说明和新建的入口。
import { Link, useNavigate } from "react-router-dom";
import { CalendarClock, Check, LoaderCircle, Plus, Settings2, Trash2, TriangleAlert } from "lucide-react";
import type { BotCard, CrewInfo } from "../api";
import { useStore } from "../store";
import { approveHere, canApproveHere } from "../quick";
import { ts, useT } from "../i18n";
import { botID, botJobOpen, useBotDelete } from "./BotEditor";
import { BotFace, faceColor } from "./BotFace";
import { CrewCard } from "./CrewCard";

export const botEditURL = (b?: { host: string; profile: string }) => "/agents?view=bot" + (b ? "&id=" + encodeURIComponent(botID(b)) : "");
export const botChatURL = (b: { host: string; profile: string }) => "/agents?with=" + encodeURIComponent(b.host + "/hermes/" + b.profile);

export function BotTeam({ info, setInfo, busy }: { info: CrewInfo; setInfo: (r: CrewInfo) => void; busy: Record<string, number> }) {
  const t = useT();
  const owner = useStore((s) => s.boot?.user?.role === "owner");
  const bots = info.bots;
  if (!bots.length && !owner) return null;
  return (
    <div className="card crew">
      <div className="card-head">
        <h2>{t("智能体")}</h2>
        <span className="muted num">{bots.length || ""}</span>
        {owner && bots.length > 0 && <Link className="btn sm primary" style={{ marginLeft: "auto" }} to={botEditURL()}><Plus />{t("新建智能体")}</Link>}
      </div>
      <div className="card-body">
        {bots.length ? <div className="crew-grid">{bots.map((b) => <BotTile key={botID(b)} b={b} owner={owner} active={busy[b.host + "/hermes/" + b.profile] ?? 0} setInfo={setInfo} />)}</div> : (
          <div className="bot-empty">
            <span className="bot-trio"><BotFace face="spark.amber" size={48} live /><BotFace face="ball.ink" size={60} live /><BotFace face="bloom.pink" size={48} live /></span>
            <div><b>{t("给自己建几个智能体")}</b><span className="muted">{t("名字、性格、管哪些事都由你定。每个有自己的记忆和会话，可以单独聊，主 Agent 也能把事情交给它们。")}</span></div>
            <Link className="btn primary" to={botEditURL()}><Plus />{t("新建智能体")}</Link>
          </div>
        )}
      </div>
    </div>
  );
}

function BotTile({ b, owner, active, setInfo }: { b: BotCard; owner: boolean; active: number; setInfo: (r: CrewInfo) => void }) {
  const t = useT();
  const nav = useNavigate();
  const req = useStore((s) => s.requests.find((r) => r.id === b.job?.request));
  const off = useStore((s) => s.hosts.find((h) => h.name === b.host)?.status.online === false);
  const remove = useBotDelete(setInfo);
  const j = b.job, open = botJobOpen(b);
  const doing = j && t(j.op === "create" ? "正在建…" : j.op === "delete" ? "正在删…" : "正在改…");
  const bad = j && !open && t(j.op === "create" ? (j.state === "denied" ? "没有批准，还没建" : "没建成") : j.op === "delete" ? "没删掉" : j.state === "denied" ? "修改没有批准" : "修改没写进去");
  const waiting = open && j!.state === "pending" && req?.state !== "running";
  return (
    <CrewCard tint={faceColor(b.face)} name={b.name} title={bad && j!.error ? ts(j!.error) : b.ready ? t("和 {name} 聊", { name: b.name }) : undefined}
      face={<BotFace face={b.face} size={52} live mood={off ? "sleep" : active > 0 || (open && j!.state === "running") ? "busy" : "idle"} />}
      text={b.duty || (b.persona ? b.persona.replace(/\s+/g, " ") : <span className="muted">{t("还没写介绍")}</span>)}
      meta={waiting ? <span className="warn-text">{t("等你批准@@会话")}</span>
        : open ? <span className="crew-busy"><LoaderCircle size={13} className="spin" />{doing}</span>
        : bad ? <span className="warn-text"><TriangleAlert size={13} />{bad}{!b.ready && owner && " · " + t("接着建")}</span>
        : active > 0 ? <span className="crew-busy"><span className="dot pulse" />{t("{n} 件进行中", { n: active })}</span>
        : <span>{off ? t("{host} 离线", { host: b.host }) : b.host + (b.model ? " · " + b.model : "")}</span>}
      act={waiting && (req && canApproveHere(req) ? <button className="btn primary sm" onClick={() => approveHere(req, { quiet: true })}><Check />{t("批准@@按钮")}</button> : <Link className="btn sm" to={"/requests/" + j!.request}>{t("去批准")}</Link>)}
      onOpen={b.ready ? () => nav(botChatURL(b)) : owner && !open ? () => nav(botEditURL(b)) : undefined}
      menu={open || !owner ? [] : [
        { icon: Settings2, label: b.ready ? t("查看资料") : t("接着建"), act: () => nav(botEditURL(b)) },
        b.ready && { icon: CalendarClock, label: t("定时工作"), act: () => nav(botChatURL(b) + "&tasks=1") },
        { icon: Trash2, label: t("删除智能体"), danger: true, line: true, act: () => remove(b) },
      ]} />
  );
}
