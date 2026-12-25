// 只比对密钥名，不读取密钥。完整 Aleph 保留原来的作用域，适配器额外绑定来源主机和实例。
import type { AppInstalled, HostApps } from "../api";

const hex = (a: Uint8Array) => Array.from(a, (v) => v.toString(16).padStart(2, "0")).join("");

// 写入应用密钥前排除地址里的凭据、参数和路径变体。网关仍会独立验证地址。
export function remoteAddress(value: string) {
  if (value.length > 300 || !/^https:\/\/(?:[a-zA-Z0-9.-]+|\[[0-9a-fA-F:.]+\])(?::[1-9]\d{0,4})?\/agent-resources$/.test(value)) return false;
  try {
    const { hostname } = new URL(value);
    if (hostname.startsWith("[")) return hostname !== "[::]" && hostname !== "[::1]" && !/^\[(?:fe[89ab]|ff)/.test(hostname);
    if (/^[0-9.]+$/.test(hostname)) return hostname === value.slice(8).split(/[:/]/)[0] &&
      !/^(?:127\.|169\.254\.|0\.0\.0\.0$|(?:22[4-9]|23\d)\.)/.test(hostname);
    return hostname.length <= 253 && hostname.includes(".") && !hostname.endsWith(".localhost") &&
      hostname.split(".").every((label) => /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/.test(label));
  } catch { return false; }
}

export const resourceScope = (host: string, instance: string, profile: string, local: string, endpoint: string) =>
  [host, instance, profile, local, endpoint].join("\n");
export const adapterScope = (adapterHost: string, adapter: string, host: string, instance: string, profile: string, local: string, endpoint: string) =>
  ["aleph-search", adapterHost, adapter, host, instance, profile, local, endpoint].join("\n");
const digest = async (text: string) => hex(new Uint8Array(await crypto.subtle.digest("SHA-256", new TextEncoder().encode(text))));
export const resourcePrefix = async (scope: string) => "aleph-res-" + (await digest(scope)).slice(0, 24) + "-";

export type ResourcePeer = AppInstalled & { host: string; key: string };
export const resourcePeers = (hosts: HostApps[], app: string) => hosts.flatMap((h) => h.error ? [] :
  h.installed.filter((x) => x.app === app && x.type === "compose" && x.known && !x.movedTo)
    .map((x) => ({ ...x, host: h.host, key: h.host + "/" + x.instance })));
export const unhealthy = (x: AppInstalled) => x.containers.some((c) => /\b(?:unhealthy|health:\s*starting)\b/i.test(c.status));
export const running = (x: AppInstalled) => x.containers.length > 0 && x.containers.every((c) => c.state === "running") && !unhealthy(x)
  && (x.app !== "aleph-search" || (x.containers.length === 2 && ["-relay", "-search"].every((suffix) => x.containers.some((c) => c.name === x.instance + suffix))))
  && (x.app !== "prowlarr" || (x.containers.length === 1 && x.containers[0].name === x.instance));

// 清单只允许小写 ASCII 主机和可选端口，plainValue 最长 128 字节。手填完整 Aleph 仍用原来的地址规则。
export const validAdapterURL = (value: string) => value.length <= 128 && /^https:\/\/[a-z0-9.:-]+$/.test(value) &&
  remoteAddress(value + "/agent-resources");

export function adapterAddress(host: string, adapterHost: string, instance: string, publicURL = "") {
  const local = host === adapterHost ? instance : "";
  const endpoint = local || !publicURL ? "" : publicURL + "/agent-resources";
  return { local, endpoint, ready: !!host && !!adapterHost && shortName.test(instance) && (!!local || validAdapterURL(publicURL)) };
}

export const shortName = /^[a-z0-9][a-z0-9-]{0,30}$/;
export type Grant = { name: string; hash: string };
export function grantsOf(value = ""): Grant[] {
  const grants = value ? value.split(",").map((s) => {
    const [name, hash] = s.split(":");
    return { name, hash };
  }) : [];
  // 格式不符或存在二义性时，整组都不能用来自动选择。
  if (grants.length > 32 || grants.some(({ name, hash }) => !shortName.test(name) || !/^[a-f0-9]{64}$/.test(hash)) ||
    grants.map((g) => g.name + ":" + g.hash).join(",") !== value ||
    new Set(grants.map((g) => g.name)).size !== grants.length ||
    new Set(grants.map((g) => g.hash.slice(0, 16))).size !== grants.length) return [];
  return grants;
}

export function matchingGrants(grants: Grant[], prefix: string, refs: string[]) {
  return prefix ? grants.flatMap((g) => {
    const ref = prefix + g.hash.slice(0, 16);
    return refs.includes(ref) ? [{ name: g.name, ref }] : [];
  }) : [];
}

// 密钥只在生成时交给写入接口，草稿和参数中仅放摘要。
export async function createGrant(scope: string, name: string, current: string, put: (ref: string, value: string) => Promise<unknown>) {
  const token = "aleph_res_" + btoa(String.fromCharCode(...crypto.getRandomValues(new Uint8Array(32))))
    .replaceAll("+", "-").replaceAll("/", "_").replace(/=+$/, "");
  const hash = await digest(token);
  const next = (current ? current + "," : "") + name + ":" + hash;
  if (!shortName.test(name) || !grantsOf(next).length) return;
  await put(await resourcePrefix(scope) + hash.slice(0, 16), token);
  return next;
}
