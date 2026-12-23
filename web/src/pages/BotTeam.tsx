// 助手团队页上的智能体：每个一张卡片（头像、名字、介绍、在哪个 Hermes 里），点开就聊；还没建过时是一段说明和新建的入口。
import { Link, useNavigate } from "react-router-dom";
import { Box, Check, LoaderCircle, MessageCircle, Plus, Settings2, Trash2, TriangleAlert } from "lucide-react";
import type { CSSProperties } from "react";
import type { BotCard, CrewInfo } from "../api";
import { useStore } from "../store";
import { approveHere, canApproveHere } from "../quick";
import { ts, useT } from "../i18n";
import { botID, botJobOpen, useBotDelete } from "./BotEditor";
import { BotFace, faceColor } from "./BotFace";

export const botEditURL = (b?: { host: string; profile: string }) => "/agents?view=bot" + (b ? "&id=" + encodeURIComponent(botID(b)) : "");
export const botChatURL = (b: { host: string; profile: string }) => "/agents?bot=" + encodeURIComponent(botID(b));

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
        {bots.length ? <div className="crew-grid bots">{bots.map((b) => <BotTile key={botID(b)} b={b} owner={owner} active={busy[b.host + "/hermes/" + b.profile] ?? 0} setInfo={setInfo} />)}</div> : (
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
  return (
    <div className={"crew-tile bot-tile" + (b.ready ? "" : " raw")} style={{ "--c": faceColor(b.face) } as CSSProperties}>
      <button className="bot-tile-main bf-hover" disabled={!b.ready} onClick={() => nav(botChatURL(b))} title={b.ready ? t("和 {name} 聊", { name: b.name }) : undefined}>
        <span className="crew-tile-top">
          <BotFace face={b.face} size={46} live mood={off ? "sleep" : active > 0 || (open && j!.state === "running") ? "busy" : "idle"} />
          <span className="crew-tile-id">
            <span className="crew-tile-name">{b.name}</span>
            <span className="crew-tile-where"><Box size={11} /> <span className="mono">{b.host}</span></span>
          </span>
        </span>
        <span className="crew-tile-duty">{b.duty || (b.persona ? b.persona.replace(/\s+/g, " ") : <span className="muted">{t("还没写介绍")}</span>)}</span>
      </button>
      {bad && <span className="bot-bad" title={j!.error && ts(j!.error)}><TriangleAlert size={13} /><span>{bad}{j!.error && <i>{ts(j!.error)}</i>}</span></span>}
      <div className="crew-tile-foot">
        {open ? j!.state === "pending" && req?.state !== "running" ? <span className="warn-text">{t("等你批准@@会话")}</span> : <span className="crew-busy"><LoaderCircle size={13} className="spin" />{doing}</span>
          : active > 0 ? <span className="crew-busy"><span className="dot pulse" />{t("{n} 件进行中", { n: active })}</span>
          : <span className="muted mono bot-model">{b.model}</span>}
        <div className="row" style={{ gap: 4 }}>
          {open ? j!.state === "pending" && (req && canApproveHere(req) ? <button className="btn primary sm" onClick={() => approveHere(req, { quiet: true })}><Check />{t("批准@@按钮")}</button> : <Link className="btn sm" to={"/requests/" + j!.request}>{t("去批准")}</Link>) : <>
            {owner && <button className="btn ghost icon sm" onClick={() => remove(b)} title={t("删除")} aria-label={t("删除") + " " + b.name}><Trash2 /></button>}
            {owner && <Link className={"btn sm" + (b.ready ? " ghost" : "")} to={botEditURL(b)}><Settings2 />{b.ready ? t("设定") : t("接着建")}</Link>}
            {b.ready && <Link className="btn sm" to={botChatURL(b)}><MessageCircle />{t("聊天@@按钮")}</Link>}
          </>}
        </div>
      </div>
    </div>
  );
}
