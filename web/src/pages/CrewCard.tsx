// 助手团队页的一张卡片：智能体和登记过的助手共用。整张点一下就聊，别的操作收在右上角的“更多”里；
// 有事要你处理（等批准、没做成）时写在最下面那行。
import type { CSSProperties, ReactNode } from "react";
import { Ellipsis } from "lucide-react";
import { Drop, type DropItem } from "../drop";
import { useT } from "../i18n";

export function CrewCard({ face, name, badge, text, meta, act, menu, onOpen, title, tint }: {
  face: ReactNode; name: string; badge?: ReactNode; text: ReactNode; meta: ReactNode; act?: ReactNode; menu: (DropItem | false | undefined)[]; onOpen?: () => void; title?: string; tint?: string;
}) {
  const t = useT();
  const more = menu.some(Boolean);
  return (
    <div className={"crew-card" + (more ? " has-more" : "")} style={tint ? { "--c": tint } as CSSProperties : undefined}>
      <button className="crew-card-main bf-hover" disabled={!onOpen} onClick={onOpen} title={title}>
        {face}
        <span className="crew-card-text">
          <span className="crew-card-name"><b>{name}</b>{badge}</span>
          <span className="crew-card-duty">{text}</span>
          <span className="crew-card-meta">{meta}</span>
        </span>
      </button>
      {more && <Drop className="crew-card-more" label={t("更多")} items={menu}><Ellipsis size={17} /></Drop>}
      {act && <div className="crew-card-act">{act}</div>}
    </div>
  );
}
