// 按主机的系统名（/etc/os-release 的 PRETTY_NAME，或 macOS、BSD、Windows 的系统名）显示发行版图标。
// 图标来自 simple-icons（CC0），随前端一起打包，不走第三方 CDN；只按需引入下面这些。
// simple-icons 里没有的主流系统（Windows、Amazon Linux、Oracle Linux、国产发行版等）用自制的图标：
// Windows 是四格窗户，其余是统一样式的字母徽章——不去仿制它们的商标图形。
// 统一用单色（跟着文字颜色）：颜色只用来表达状态和风险等级。认不出来时不显示图标。
import {
  siAlmalinux, siAlpinelinux, siAndroid, siApple, siArchlinux, siAsahilinux, siCachyos, siCentos, siDebian, siDeepin, siElementary,
  siEndeavouros, siFedora, siFreebsd, siGentoo, siKalilinux, siKubuntu, siLinuxmint, siLubuntu, siManjaro, siMxlinux, siNetbsd, siNixos,
  siOpenbsd, siOpenmediavault, siOpensuse, siOpenwrt, siOpnsense, siPfsense, siPopos, siProxmox, siQubesos, siRaspberrypi, siRedhat,
  siRockylinux, siSlackware, siSolus, siSuse, siSynology, siTails, siTalos, siTruenas, siUbuntu, siUbuntumate, siUnraid, siVoidlinux,
  siXubuntu, siZorin,
} from "simple-icons";

type Icon = { title: string; path?: string; badge?: string };

// 自制的图标。
const windows: Icon = { title: "Windows", path: "M3 3h8.4v8.4H3zM12.6 3H21v8.4h-8.4zM3 12.6h8.4V21H3zM12.6 12.6H21V21h-8.4z" };
const badge = (title: string, text: string): Icon => ({ title, badge: text });

// 顺序要紧：衍生版排在它的上游前面（Kubuntu 在 Ubuntu 前，Raspbian 在 Debian 前，openSUSE 在 SUSE 前）。
const rules: [RegExp, Icon][] = [
  [/windows/, windows],
  [/amazon linux/, badge("Amazon Linux", "AL")], [/oracle linux/, badge("Oracle Linux", "OL")],
  [/openeuler|euleros/, badge("openEuler", "Eu")], [/anolis/, badge("Anolis OS", "An")], [/kylin|麒麟/, badge("Kylin", "Ky")],
  [/\buos\b|uniontech|统信/, badge("UOS", "U")], [/opencloudos/, badge("OpenCloudOS", "OC")], [/tencentos/, badge("TencentOS", "TO")],
  [/alibaba cloud linux|alinux|aliyun linux/, badge("Alibaba Cloud Linux", "Ac")], [/cloudlinux/, badge("CloudLinux", "CL")],
  [/clear linux/, badge("Clear Linux", "Cl")], [/flatcar/, badge("Flatcar", "Fc")], [/photon/, badge("Photon OS", "Ph")],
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
      {ic.badge ? (
        <>
          <rect x="1.5" y="1.5" width="21" height="21" rx="5" fill="none" stroke="currentColor" strokeWidth="2" />
          <text x="12" y="12.5" textAnchor="middle" dominantBaseline="central" fontSize={ic.badge.length > 1 ? 10.5 : 13} fontWeight="700" letterSpacing="-0.3">{ic.badge}</text>
        </>
      ) : <path d={ic.path} />}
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
