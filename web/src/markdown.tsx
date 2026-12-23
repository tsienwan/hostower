// Markdown 的安全显示：不解析里面的 HTML，外部图片不加载，只有 http(s) 链接能点。文件预览和助手的回复共用。
// 解析库用到时才下载，下载完之前显示 loading。showTags：HTML 标签当成普通文字显示出来（助手回复里的 <名称> 不能丢），不给就略去。
import { memo, useEffect, useRef, useState, type ReactNode } from "react";
import { useT } from "./i18n";

type Mods = { Md: typeof import("react-markdown").default; gfm: typeof import("remark-gfm").default };
let loaded: Mods | null = null;

type Node = { type: string; value?: string; children?: unknown[] };
// 一格文字大约多宽，中日韩文字算两个字宽。短的格子不折行（免得把 web-1 拆成两行），长的才折。
const width = (n: Node): number => n.type === "text"
  ? [...(n.value ?? "")].reduce((w, c) => w + (c > "\u2e80" ? 2 : 1), 0)
  : (n.children ?? []).reduce<number>((w, c) => w + width(c as Node), 0);
const cell = (n: unknown) => (n && width(n as Node) <= 14 ? "tight" : "loose");

/** 表格：列太多、放不下时可以横向滚动，右边渐隐表示后面还有。 */
function Table({ children }: { children?: ReactNode }) {
  const ref = useRef<HTMLTableElement>(null);
  const [more, setMore] = useState(false);
  const look = () => { const el = ref.current; if (el) setMore(el.scrollWidth - el.clientWidth - el.scrollLeft > 2); };
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const ro = new ResizeObserver(look);
    ro.observe(el);
    return () => ro.disconnect();
  }, []);
  return <table ref={ref} className={more ? "more" : undefined} onScroll={look}>{children}</table>;
}

type Props = { text: string; className: string; loading: ReactNode; showTags?: boolean };

function MarkdownView({ text, className, loading, showTags }: Props) {
  const t = useT();
  const [mods, setMods] = useState<Mods | null>(loaded);
  useEffect(() => {
    if (mods) return;
    let on = true;
    Promise.all([import("react-markdown"), import("remark-gfm")]).then(([a, b]) => { loaded = { Md: a.default, gfm: b.default }; if (on) setMods(loaded); });
    return () => { on = false; };
  }, [mods]);
  if (!mods) return <>{loading}</>;
  const { Md, gfm } = mods;
  return (
    <div className={className}>
      <Md
        remarkPlugins={[gfm]}
        skipHtml={!showTags}
        components={{
          // 外部图片不加载（也加载不了：内容安全策略不允许），只显示说明文字。
          img: ({ alt, src }) => <span className="pv-img-alt" title={typeof src === "string" ? src : undefined}>[{alt || t("图片")}]</span>,
          a: ({ href, children }) => /^https?:\/\//i.test(href ?? "")
            ? <a href={href} target="_blank" rel="noreferrer noopener">{children}</a>
            : <span className="pv-link">{children}</span>,
          table: ({ children }) => <Table>{children}</Table>,
          th: ({ node, children, style }) => <th className={cell(node)} style={style}>{children}</th>,
          td: ({ node, children, style }) => <td className={cell(node)} style={style}>{children}</td>,
        }}
      >{text}</Md>
    </div>
  );
}

/** 内容没变就不重新解析：会话页每几秒就因为主机状态刷新一次，一段长对话全部重来一遍手机会发烫。
 * loading 每次都是新的，只在解析库下载完之前用，不参与比较；换语言由组件里的 useT 自己触发。 */
export const Markdown = memo(MarkdownView, (a, b) => a.text === b.text && a.className === b.className && a.showTags === b.showTags);
