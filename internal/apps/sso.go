package apps

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/tsienwan/hostower/internal/snippet"
)

// 统一登录（Authelia）的设置：登录要求、要不要用 Passkey 直接登录、接入的应用（OIDC 客户端）。
//
// 设置记在实例目录的 config.json 里（Record.Config["sso"]，一段 JSON），整份生成为容器里的 /config/sso.yml，
// Authelia 启动时和清单里的基础配置合在一起读。改设置时先写新文件、在容器里校验（authelia config validate），
// 通过才换上并重启；不通过就退回原来的文件，服务不受影响。
//
// 接入应用的客户端密钥来自应用密钥：经标准输入交给容器，在容器里算成 PBKDF2 摘要再存（/config/secrets/<编号>），
// 主机上不留明文，命令和审计里只有应用密钥的名字。

// SSOConfig 是统一登录的设置。
type SSOConfig struct {
	// Policy 是经它登录的最低要求：two_factor（密码加动态码，或密码加 Passkey）| one_factor（单用密码或单用 Passkey）。
	Policy string `json:"policy"`
	// Passkey 为真时可以只用 Passkey 登录（不输用户名和密码）。按 Authelia 的算法这只算“一步”。
	Passkey bool        `json:"passkey"`
	Clients []SSOClient `json:"clients"`
	// AutheliaUI 为真时用 Authelia 自带的登录界面；默认用 Hostower 设计的那套（hostower portal）。
	AutheliaUI bool `json:"autheliaUI,omitempty"`
}

// SSOClient 是一个接入的应用（OIDC 客户端）。
type SSOClient struct {
	ID        string   `json:"id"`        // 客户端编号，应用里填的 Client ID
	Name      string   `json:"name"`      // 显示名
	Redirects []string `json:"redirects"` // 回调地址
	// Auth 是应用换令牌时怎么证明自己：none（公开客户端，用 PKCE，不要密钥）| client_secret_basic | client_secret_post。
	Auth string `json:"auth"`
	// Secret 是客户端密钥用的应用密钥名（Auth 不是 none 时必填）。
	Secret string `json:"secret,omitempty"`
}

// 登录要求。
const (
	SSOTwoFactor = "two_factor"
	SSOOneFactor = "one_factor"
)

const (
	maxSSOClients   = 20
	maxSSORedirects = 5
	// ssoConfigFile 是容器里由面板生成的那份配置（清单里的启动脚本在它不存在时写一份默认的）。
	ssoConfigFile = "/config/sso.yml"
	// ssoSecretPrefix 是标准输入里客户端密钥的变量名前缀：OIDC_<编号，大写，- 换成 _>。
	ssoSecretPrefix = "OIDC_"
)

var (
	ssoClientIDRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,31}$`)
	// 回调地址只收 https（Authelia 也只在 localhost 上放行 http），不带查询串和片段；它原样写进配置。
	ssoRedirectRe = regexp.MustCompile(`^https://[a-z0-9]([a-z0-9.-]{0,251}[a-z0-9])?(:[0-9]{1,5})?(/[A-Za-z0-9._~%/+-]*)?$`)
)

// ParseSSO 读出一个实例记下的统一登录设置；没设过时是默认值（两步，不用 Passkey 直接登录，没有接入的应用）。
func ParseSSO(rec Record) SSOConfig {
	c := SSOConfig{Policy: SSOTwoFactor}
	if raw := rec.Config["sso"]; raw != "" {
		var x SSOConfig
		if json.Unmarshal([]byte(raw), &x) == nil && x.Check() == nil {
			c = x
		}
	}
	if c.Clients == nil {
		c.Clients = []SSOClient{}
	}
	return c
}

// Check 校验设置。
func (c *SSOConfig) Check() error {
	if c.Policy != SSOTwoFactor && c.Policy != SSOOneFactor {
		return errors.New("登录要求只能是两步或一步")
	}
	if len(c.Clients) > maxSSOClients {
		return fmt.Errorf("接入的应用最多 %d 个", maxSSOClients)
	}
	seen := map[string]bool{}
	for i := range c.Clients {
		x := &c.Clients[i]
		x.ID, x.Name = strings.TrimSpace(x.ID), strings.TrimSpace(x.Name)
		if !ssoClientIDRe.MatchString(x.ID) {
			return fmt.Errorf("应用编号 %q 不合法：小写字母、数字和连字符，2 到 32 个字符", x.ID)
		}
		if seen[x.ID] {
			return fmt.Errorf("应用编号 %s 重复了", x.ID)
		}
		seen[x.ID] = true
		// 显示名会写进 Authelia 的配置，而那份配置要经过它的模板展开：不能有花括号、引号、反斜杠和控制字符。
		if n := len([]rune(x.Name)); n == 0 || n > 40 || strings.ContainsAny(x.Name, "{}\"'\\`$") || strings.ContainsFunc(x.Name, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
			return fmt.Errorf("%s：显示名要 1 到 40 个字，不能有花括号、引号、反斜杠和 $", x.ID)
		}
		if len(x.Redirects) == 0 || len(x.Redirects) > maxSSORedirects {
			return fmt.Errorf("%s：回调地址要有 1 到 %d 个", x.ID, maxSSORedirects)
		}
		for j, u := range x.Redirects {
			u = strings.TrimSpace(u)
			if !ssoRedirectRe.MatchString(u) || strings.Contains(u, "..") {
				return fmt.Errorf("%s：回调地址 %q 不合法：要是 https:// 开头的完整地址，不带 ? 和 #", x.ID, u)
			}
			x.Redirects[j] = u
		}
		switch x.Auth {
		case "none":
			x.Secret = ""
		case "client_secret_basic", "client_secret_post":
			if !SecretNameRe.MatchString(x.Secret) {
				return fmt.Errorf("%s：要选一个应用密钥当客户端密钥", x.ID)
			}
		default:
			return fmt.Errorf("%s：换令牌的方式只能是公开客户端（PKCE）、client_secret_basic 或 client_secret_post", x.ID)
		}
	}
	return nil
}

// SSOSecretEnv 是一个客户端的密钥在标准输入里的变量名。
func SSOSecretEnv(id string) string {
	return ssoSecretPrefix + strings.ToUpper(strings.ReplaceAll(id, "-", "_"))
}

// SSOPlan 是改统一登录设置要执行的命令和要送进标准输入的应用密钥。
type SSOPlan struct {
	Command string
	// Secrets 是“变量名 → 应用密钥名”，以 envfile 的格式送进标准输入。
	Secrets map[string]string
}

// ssoYAML 渲染 /config/sso.yml。字符串都用 JSON 的写法（也是合法的 YAML 双引号字符串）。
// 里面的 {{ secret … }} 由 Authelia 的模板过滤器在启动时展开：签名密钥和客户端密钥的摘要都在容器自己的 /config 里。
func (c SSOConfig) ssoYAML(cookieDomain string) string {
	q := func(s string) string { b, _ := json.Marshal(s); return string(b) }
	var b strings.Builder
	b.WriteString("# 由 Hostower 生成，在面板上改；直接改这个文件会在下次保存设置时被覆盖。\n")
	b.WriteString("webauthn:\n  enable_passkey_login: " + fmt.Sprint(c.Passkey) + "\n")
	b.WriteString("access_control:\n  default_policy: deny\n  rules:\n")
	b.WriteString("    - domain: [" + q(cookieDomain) + ", " + q("*."+cookieDomain) + "]\n      policy: " + c.Policy + "\n")
	if len(c.Clients) == 0 {
		return b.String()
	}
	b.WriteString("identity_providers:\n  oidc:\n")
	b.WriteString("    hmac_secret: {{ secret \"/config/keys/hmac\" | msquote }}\n")
	b.WriteString("    jwks:\n      - key: {{ secret \"/config/keys/private.pem\" | mindent 10 \"|\" | msquote }}\n")
	b.WriteString("    clients:\n")
	for _, x := range c.Clients {
		b.WriteString("      - client_id: " + q(x.ID) + "\n")
		b.WriteString("        client_name: " + q(x.Name) + "\n")
		if x.Auth == "none" {
			b.WriteString("        public: true\n        require_pkce: true\n        pkce_challenge_method: \"S256\"\n")
		} else {
			// 模板先于 YAML 展开：展开后是双引号里的 PBKDF2 摘要（只有字母、数字和 $ . /）。
			b.WriteString("        client_secret: \"{{ secret \"/config/secrets/" + x.ID + "\" }}\"\n")
		}
		b.WriteString("        token_endpoint_auth_method: " + q(x.Auth) + "\n")
		b.WriteString("        authorization_policy: " + q(c.Policy) + "\n")
		b.WriteString("        consent_mode: \"implicit\"\n")
		var rs []string
		for _, u := range x.Redirects {
			rs = append(rs, q(u))
		}
		b.WriteString("        redirect_uris: [" + strings.Join(rs, ", ") + "]\n")
		b.WriteString("        scopes: [\"openid\", \"profile\", \"email\", \"groups\"]\n")
	}
	return b.String()
}

// portalJSON 是登录界面的设置（见 internal/portal）：品牌名是登录状态通用的那个域名。
// 没登录的人也看得到这份设置，所以不带接入了哪些应用。
func (c SSOConfig) portalJSON(cookieDomain string) string {
	b, _ := json.Marshal(struct {
		Enabled bool   `json:"enabled"`
		Brand   string `json:"brand"`
		Passkey bool   `json:"passkey"`
	}{!c.AutheliaUI, cookieDomain, c.Passkey})
	return string(b)
}

// ssoApplyScript 在容器里运行：从标准输入读客户端密钥、算成摘要，换上新的 sso.yml 和密钥目录，
// 再用 Authelia 自己的校验把关；不通过就把原来的放回去。
const ssoApplyScript = `set -e; umask 077; cd /config
rm -rf secrets.new; mkdir secrets.new
while IFS= read -r l; do
  [ -n "$l" ] || continue
  k="${l%%=*}"; v="${l#*=}"
  n="$(printf %s "${k#` + ssoSecretPrefix + `}" | tr "A-Z_" "a-z-")"
  case "$n" in ""|*[!a-z0-9-]*) echo "客户端编号不对：$k" >&2; exit 1;; esac
  h="$(authelia crypto hash generate pbkdf2 --variant sha512 --password "$v" | sed -n "s/^Digest: //p")"
  [ -n "$h" ] || { echo "算客户端密钥的摘要失败：$n" >&2; exit 1; }
  printf %s "$h" > "secrets.new/$n"
done
rm -rf secrets.old sso.yml.old
[ ! -e secrets ] || mv secrets secrets.old
mv secrets.new secrets
[ ! -e sso.yml ] || mv sso.yml sso.yml.old
mv sso.yml.new sso.yml
if ! authelia config validate --config /etc/hostower/authelia.yml --config /config/sso.yml >&2; then
  rm -rf secrets; [ ! -e secrets.old ] || mv secrets.old secrets
  rm -f sso.yml; [ ! -e sso.yml.old ] || mv sso.yml.old sso.yml
  exit 1
fi`

// PlanSSO 渲染“改统一登录设置”：写新配置、在容器里校验后换上、重启 Authelia、等它起来，再记下设置。
func (a *App) PlanSSO(rec Record, c SSOConfig) (*SSOPlan, error) {
	if !a.SSO || rec.App != a.Name || rec.Type != TypeCompose || !InstanceRe.MatchString(rec.Instance) {
		return nil, errors.New("这个应用没有统一登录的设置")
	}
	if a.EffectiveRecord(rec).Version != a.Version {
		return nil, fmt.Errorf("先把 %s 更新到目录里的版本（%s）再改设置：新版本带了 Hostower 的登录界面", a.Title, a.Version)
	}
	if err := c.Check(); err != nil {
		return nil, err
	}
	domain := rec.Params["domain"]
	if !plainValue(domain) || !strings.Contains(ParentDomain(domain), ".") {
		return nil, errors.New("主机上记下的登录页域名不对：先在“修改设置”里填好它")
	}
	plan := &SSOPlan{Secrets: map[string]string{}}
	for _, x := range c.Clients {
		if x.Secret != "" {
			plan.Secrets[SSOSecretEnv(x.ID)] = x.Secret
		}
	}
	inst := rec.Instance
	ctr := inst + "-authelia" // compose 里有两个服务（authelia、portal），容器名是“实例名-服务名”
	var b strings.Builder
	w := func(s string) { b.WriteString(s) }
	w(`a="$HOME/.hostower/apps/` + inst + `"; `)
	w(`[ -f "$a/app.json" ] || { echo 'hostower: 主机上没有这个实例'; exit 3; }; `)
	w(`[ "$(docker inspect -f '{{.State.Running}}' ` + ctr + ` 2>/dev/null)" = true ] || { echo 'hostower: Authelia 没在运行：先启动它'; exit 3; }; `)
	w(`docker exec -i ` + ctr + ` sh -c 'umask 077; cat > /config/sso.yml.new' <<'` + heredocTag + `' || exit 1` + "\n")
	w(c.ssoYAML(ParentDomain(domain)))
	w(heredocTag + "\n")
	w(`docker exec -i ` + ctr + ` sh -c ` + snippet.Quote(ssoApplyScript))
	if len(plan.Secrets) == 0 {
		w(` </dev/null`)
	}
	w(` || { echo 'hostower: 新设置没通过 Authelia 的校验，已退回原来的设置'; exit 1; }; `)
	w(`docker restart ` + ctr + ` >/dev/null || exit 1; `)
	w(`i=0; until docker exec ` + ctr + ` /app/healthcheck.sh >/dev/null 2>&1; do i=$((i+1)); `)
	w(`if [ "$i" -ge 60 ]; then echo 'hostower: Authelia 一分钟内没有起来，最近的日志：'; docker logs --tail 30 ` + ctr + ` 2>&1; exit 1; fi; sleep 1; done; `)
	// 登录界面的设置：hostower portal 每秒读一次，不用重启。这份文件不含密钥，所以给别的账号读（portal 容器不是 root）。
	w(`docker exec -i ` + ctr + ` sh -c 'mkdir -p /config/portal && chmod 755 /config/portal && cat > /config/portal/portal.json.new && chmod 644 /config/portal/portal.json.new && mv -f /config/portal/portal.json.new /config/portal/portal.json' <<'` + heredocTag + `' || exit 1` + "\n")
	w(c.portalJSON(ParentDomain(domain)) + "\n")
	w(heredocTag + "\n")
	cj, _ := json.Marshal(c)
	cfg, _ := json.Marshal(struct {
		Instance string            `json:"instance"`
		Config   map[string]string `json:"config"`
	}{inst, map[string]string{"sso": string(cj)}})
	w(`printf '%s\n' ` + snippet.Quote(string(cfg)) + ` > "$a/config.json"; `)
	w(`echo 'hostower: 统一登录的设置已生效'`)
	plan.Command = b.String()
	return plan, nil
}
