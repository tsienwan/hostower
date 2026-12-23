// 回复里提到的图片和文档：图片直接显示缩略图，点开看大图；PDF、Word、表格、PPT 这些显示成卡片，点开就在页面上看。
// 路径由服务端从回复里认出来（gateway 的 replyFiles），取的是写这条回复的助手那里的文件；预览和“文件”页用同一套（preview.tsx）。
import { useEffect, useRef, useState } from "react";
import { Download, FileArchive, FileSpreadsheet, FileText, ImageOff, Presentation, type LucideIcon } from "lucide-react";
import { api, type ChatReply } from "../api";
import { BinaryPreview, RemoteText, imageURL, keepBinary, previewKind, textKinds } from "../preview";
import { ts, useT } from "../i18n";
import { Modal } from "../ui";

const base = (p: string) => p.slice(p.lastIndexOf("/") + 1);
const ext = (p: string) => p.slice(p.lastIndexOf(".") + 1).toLowerCase();

const docs: Record<string, { label: string; icon: LucideIcon; tone: string }> = {
  pdf: { label: "PDF", icon: FileText, tone: "pdf" },
  doc: { label: "Word", icon: FileText, tone: "word" }, docx: { label: "Word", icon: FileText, tone: "word" },
  xls: { label: "Excel", icon: FileSpreadsheet, tone: "sheet" }, xlsx: { label: "Excel", icon: FileSpreadsheet, tone: "sheet" },
  csv: { label: "CSV", icon: FileSpreadsheet, tone: "sheet" }, tsv: { label: "TSV", icon: FileSpreadsheet, tone: "sheet" },
  ppt: { label: "PowerPoint", icon: Presentation, tone: "slides" }, pptx: { label: "PowerPoint", icon: Presentation, tone: "slides" },
  md: { label: "Markdown", icon: FileText, tone: "text" }, zip: { label: "ZIP", icon: FileArchive, tone: "text" },
};

export function ReplyFiles({ chat, turn, r }: { chat: string; turn: number; r: ChatReply }) {
  return r.files?.length ? <FileCards files={r.files.map((path) => ({ path, url: api.chatFileURL(chat, turn, r, path) }))} /> : null;
}

/** 一组文件：图片是缩略图，别的是卡片，点开就看。note 是资料库里交给你的时间：写在卡片的种类后面、图片的名字下面。回复和资料库共用。 */
export function FileCards({ files }: { files: { path: string; url: string; note?: string }[] }) {
  const t = useT();
  const [open, setOpen] = useState<{ path: string; url: string } | null>(null);
  const pics = files.filter((f) => previewKind(f.path) === "image"), rest = files.filter((f) => !pics.includes(f));
  return (
    <div className="chat-files">
      {pics.length > 0 && (
        <div className={"chat-pics" + (pics[0].note ? " shelf" : pics.length > 1 ? " many" : "")}>
          {pics.map((f) => {
            const pic = <Picture key={f.url} url={f.url} path={f.path} onOpen={() => setOpen(f)} />;
            return f.note ? <figure key={f.url}>{pic}<figcaption><b>{base(f.path)}</b><span>{f.note}</span></figcaption></figure> : pic;
          })}
        </div>
      )}
      {rest.length > 0 && (
        <div className="chat-docs">
          {rest.map((f) => {
            const p = f.path;
            const d = docs[ext(p)] ?? docs.md;
            const kind = previewKind(p);
            const body = <><span className={"chat-doc-icon " + d.tone}><d.icon /></span><span className="chat-doc-text"><b>{base(p)}</b><span>{f.note ? d.label + " · " + f.note : d.label}</span></span></>;
            // 页面上看不了的（压缩包、旧版 Office）点了就是下载。
            return kind && kind !== "legacy"
              ? <button key={f.url} type="button" className="chat-doc" title={p} onClick={() => setOpen(f)}>{body}</button>
              : <a key={f.url} className="chat-doc" title={p} href={f.url} download={base(p)}>{body}<Download className="chat-doc-dl" aria-label={t("下载")} /></a>;
          })}
        </div>
      )}
      {open && <FileView url={open.url} path={open.path} onClose={() => setOpen(null)} />}
    </div>
  );
}

function Picture({ url, path, onOpen }: { url: string; path: string; onOpen: () => void }) {
  const t = useT();
  const box = useRef<HTMLButtonElement>(null);
  const [src, setSrc] = useState("");
  const [error, setError] = useState("");
  // 滚到附近才去主机上取：长会话里翻不到的图不读。
  useEffect(() => {
    const el = box.current;
    if (!el) return;
    let on = true;
    const io = new IntersectionObserver((list) => {
      if (!list.some((x) => x.isIntersecting)) return;
      io.disconnect();
      keepBinary(url).then((d) => imageURL(d, path)).then((s) => { if (on) setSrc(s); }).catch((e: Error) => { if (on) setError(e.message); });
    }, { rootMargin: "300px" });
    io.observe(el);
    return () => { on = false; io.disconnect(); };
  }, [url, path]);
  if (error) return <div className="chat-pic-gone"><ImageOff size={15} /><span><b>{base(path)}</b>{ts(error)}</span></div>;
  return (
    <button ref={box} type="button" className={"chat-pic" + (src ? "" : " loading")} onClick={onOpen} disabled={!src} title={path} aria-label={t("打开 {name}", { name: base(path) })}>
      {src && <img src={src} alt={base(path)} onError={() => setError(t("图片打不开"))} />}
    </button>
  );
}

function FileView({ url, path, onClose }: { url: string; path: string; onClose: () => void }) {
  const t = useT();
  const kind = previewKind(path)!;
  return (
    <Modal title={base(path)} wide="xl" onClose={onClose} footer={<>
      <a className="btn" href={url} download={base(path)}><Download />{t("下载")}</a>
      <button className="btn primary" onClick={onClose}>{t("关闭")}</button>
    </>}>
      {textKinds.includes(kind) ? <RemoteText url={url} kind={kind} /> : <BinaryPreview url={url} path={path} kind={kind} />}
    </Modal>
  );
}
