// 问 OpenClaw 自己：现在能用哪些模型、每个模型认哪几档思考强度。只读，不带出任何凭据。
import fs from "node:fs";
import path from "node:path";
import { execFile } from "node:child_process";
import { pathToFileURL } from "node:url";
const bin = fs.realpathSync(process.argv[1]), dist = path.join(path.dirname(bin), "dist");
const ask = (...args) => new Promise((done) => execFile(process.execPath, [bin, ...args], { timeout: 60000, maxBuffer: 1 << 26 }, (err, out) => {
  try { done(JSON.parse(out.slice(out.search(/[[{]/)))); } catch { done(null); }
}));
const [list, own] = await Promise.all([ask("models", "list", "--json"), ask("config", "get", "models.providers", "--json")]);
if (!list) { console.error("hostower: openclaw models list 没有给出模型清单"); process.exit(1); }
// 档位由它自己的模块回答，发布包里的文件名每版不同，按导出的名字找。
let levels = null;
try {
  for (const n of fs.readdirSync(dist)) {
    if (!/^thinking-[\w-]+\.m?js$/.test(n)) continue;
    const m = /\blistThinkingLevels as (\w+)/.exec(fs.readFileSync(path.join(dist, n), "utf8"));
    if (m) { levels = (await import(pathToFileURL(path.join(dist, n)).href))[m[1]]; break; }
  }
} catch {}
const split = (k) => [k.slice(0, k.indexOf("/")), k.slice(k.indexOf("/") + 1)];
// 自己加的供应商：配置里没写明能思考的模型，它不让调。
const plain = (p, id) => own?.[p]?.models?.some((m) => m.id === id && !m.reasoning);
const models = (list.models || []).filter((m) => m.available && !m.missing);
console.log("\n@caps " + JSON.stringify(models.map((m) => {
  const [p, id] = split(m.key);
  let e = null;
  try { e = plain(p, id) ? [] : [...levels(p, id, own?.[p]?.models?.map((x) => ({ provider: p, id: x.id, reasoning: x.reasoning })))]; } catch {}
  return { key: m.key, name: m.name, efforts: e, on: (m.tags || []).includes("default") };
})));
process.exit(0);
