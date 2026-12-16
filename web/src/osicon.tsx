// 按主机的系统名（/etc/os-release 的 PRETTY_NAME，或 macOS、BSD、Windows 的系统名）显示发行版图标。
// 图标来自 simple-icons（CC0），随前端一起打包，不走第三方 CDN；只按需引入下面这些。
// simple-icons 里没有的主流系统，用它们官网上的官方标志描成的单色图形（osicon-traced.ts）；
// Windows 的标志就是四格窗户，直接画出来。官网上找不到自己标志的（Oracle Linux、TencentOS、Alibaba Cloud Linux）用 Linux 的企鹅。
// 统一用单色（跟着文字颜色）：颜色只用来表达状态和风险等级。认不出来时不显示图标。
import {
  siAlmalinux, siAlpinelinux, siAndroid, siApple, siArchlinux, siAsahilinux, siCachyos, siCentos, siDebian, siDeepin, siElementary,
  siEndeavouros, siFedora, siFreebsd, siGentoo, siKalilinux, siKubuntu, siLinuxmint, siLubuntu, siManjaro, siMxlinux, siNetbsd, siNixos,
  siOpenbsd, siOpenmediavault, siOpensuse, siOpenwrt, siOpnsense, siPfsense, siPopos, siProxmox, siQubesos, siRaspberrypi, siRedhat,
  siRockylinux, siSlackware, siSolus, siSuse, siSynology, siTails, siTalos, siTruenas, siUbuntu, siUbuntumate, siUnraid, siVoidlinux,
  siXubuntu, siZorin, siLinux,
} from "simple-icons";
import * as traced from "./osicon-traced";

type Icon = { title: string; path: string };

const windows: Icon = { title: "Windows", path: "M3 3h8.4v8.4H3zM12.6 3H21v8.4h-8.4zM3 12.6h8.4V21H3zM12.6 12.6H21V21h-8.4z" };
const own = (title: string, path: string): Icon => ({ title, path });
const tux = (title: string): Icon => ({ title, path: siLinux.path });

// 顺序要紧：衍生版排在它的上游前面（Kubuntu 在 Ubuntu 前，Raspbian 在 Debian 前，openSUSE 在 SUSE 前）。
const rules: [RegExp, Icon][] = [
  [/windows/, windows],
  [/amazon linux/, own("Amazon Linux", traced.amazonLinux)], [/oracle linux/, tux("Oracle Linux")],
  [/openeuler|euleros/, own("openEuler", traced.openEuler)], [/anolis/, own("Anolis OS", traced.anolis)], [/kylin|麒麟/, own("Kylin", traced.kylin)],
  [/\buos\b|uniontech|统信/, own("UOS", traced.uos)], [/opencloudos/, own("OpenCloudOS", traced.openCloudOS)], [/tencentos/, tux("TencentOS")],
  [/alibaba cloud linux|alinux|aliyun linux/, tux("Alibaba Cloud Linux")], [/cloudlinux/, own("CloudLinux", traced.cloudLinux)],
  [/clear linux/, own("Clear Linux", traced.clearLinux)], [/flatcar/, own("Flatcar", traced.flatcar)], [/photon/, own("Photon OS", traced.photon)],
  [/kubuntu/, siKubuntu], [/xubuntu/, siXubuntu], [/lubuntu/, siLubuntu], [/ubuntu mate/, siUbuntumate], [/pop!?_?os/, siPopos],
  [/elementary/, siElementary], [/zorin/, siZorin], [/linux ?mint/, siLinuxmint], [/ubuntu/, siUbuntu],
  [/raspbian|raspberry/, siRaspberrypi], [/kali/, siKalilinux], [/deepin/, siDeepin], [/mx ?linux/, siMxlinux],
  [/proxmox/, siProxmox], [/openmediavault/, siOpenmediavault], [/truenas/, siTruenas], [/debian/, siDebian],
  [/rocky/, siRockylinux], [/alma ?linux/, siAlmalinux], [/centos/, siCentos], [/red ?hat|rhel/, siRedhat], [/fedora/, siFedora],
  [/opensuse/, siOpensuse], [/suse|sles/, siSuse],
  [/alpine/, siAlpinelinux], [/manjaro/, siManjaro], [/endeavour/, siEndeavouros], [/cachyos/, siCachyos], [/arch ?linux/, siArchlinux],
  [/asahi/, siAsahilinux], [/gentoo/, siGentoo], [/nixos/, siNixos], [/void/, siVoidlinux], [/slackware/, siSlackware], [/solus/, siSolus],
  [/tails/, siTails], [/qubes/, siQubesos], [/talos/, siTalos], [/openwrt/, siOpenwrt], [/unraid/, siUnraid],
  [/synology|\bdsm\b/, siSynology], [/pfsense/, siPfsense], [/opnsense/, siOpnsense],
  [/freebsd/, siFreebsd], [/openbsd/, siOpenbsd], [/netbsd/, siNetbsd], [/android/, siAndroid], [/mac ?os|darwin|os x/, siApple],
];

export function osIcon(os?: string): Icon | undefined {
  const s = (os ?? "").toLowerCase();
  if (!s) return undefined;
  return rules.find(([re]) => re.test(s))?.[1];
}

/**
 * 系统图标。reserve：认不出来时也占住同样的宽度（表格里一列对齐用）；否则什么都不画。
 * 图标只是装饰，旁边总有系统名的文字，所以对读屏隐藏。
 */
export function OsIcon({ os, reserve }: { os?: string; reserve?: boolean }) {
  const ic = osIcon(os);
  if (!ic) return reserve ? <span className="os-icon" aria-hidden /> : null;
  return (
    <svg className="os-icon" viewBox="0 0 24 24" aria-hidden focusable="false">
      <title>{ic.title}</title>
      <path d={ic.path} />
    </svg>
  );
}

/**
 * 列表里用的短系统名：去掉“GNU/Linux”、括号里的代号和“LTS”这类后缀，保留发行版和版本号。
 * 比如 “Debian GNU/Linux 12 (bookworm)” → “Debian 12”，“Ubuntu 24.04.1 LTS” → “Ubuntu 24.04.1”。
 */
export function shortOs(os?: string): string | undefined {
  if (!os) return os;
  const s = os.replace(/\s*\([^)]*\)/g, "").replace(/\bGNU\/Linux\b/g, "").replace(/\s+LTS\b/g, "").replace(/\s{2,}/g, " ").trim();
  return s || os;
}
