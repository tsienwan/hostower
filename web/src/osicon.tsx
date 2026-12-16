// 按主机的系统名（/etc/os-release 的 PRETTY_NAME，或 macOS、BSD 的系统名）显示发行版图标。
// 图标来自 simple-icons（CC0），随前端一起打包，不走第三方 CDN；只按需引入下面这些。
// 统一用单色（跟着文字颜色）：颜色只用来表达状态和风险等级。认不出来时不显示图标。
import {
  siAlmalinux, siAlpinelinux, siAndroid, siApple, siArchlinux, siAsahilinux, siCachyos, siCentos, siDebian, siDeepin, siElementary,
  siEndeavouros, siFedora, siFreebsd, siGentoo, siKalilinux, siKubuntu, siLinuxmint, siLubuntu, siManjaro, siMxlinux, siNetbsd, siNixos,
  siOpenbsd, siOpenmediavault, siOpensuse, siOpenwrt, siOpnsense, siPfsense, siPopos, siProxmox, siQubesos, siRaspberrypi, siRedhat,
  siRockylinux, siSlackware, siSolus, siSuse, siSynology, siTails, siTalos, siTruenas, siUbuntu, siUbuntumate, siUnraid, siVoidlinux,
  siXubuntu, siZorin,
} from "simple-icons";

type Icon = { title: string; path: string };

// 顺序要紧：衍生版排在它的上游前面（Kubuntu 在 Ubuntu 前，Raspbian 在 Debian 前，openSUSE 在 SUSE 前）。
const rules: [RegExp, Icon][] = [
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
