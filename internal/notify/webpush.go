package notify

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// 手机和浏览器的推送（Web Push）：一个渠道就是一台设备上的一个浏览器。
//
// 浏览器打开推送时，从它自己厂商的推送服务（谷歌、苹果、Mozilla、微软）那里得到一个地址和一对密钥交给面板；
// 面板用这对密钥把内容加密（RFC 8291）再发到那个地址，推送服务只能转发，看不到内容。
// 面板自己的身份是一对签名密钥（VAPID，RFC 8292），第一次用到时生成，存在凭据存储里（notify/vapid）。
// 通知里照旧只有摘要和一个回到页面的链接，不能在通知上批准。

// WebPushConf 是推送渠道里不算机密的部分。
type WebPushConf struct {
	// Sub 是推送地址的指纹：页面用它认出“这台设备”是列表里的哪一个。
	Sub string `json:"sub"`
	// Service 是推送服务的主机名，只用来显示。
	Service string `json:"service"`
}

// 只认各家浏览器的推送服务，不能随便填一个地址，免得推送被拿来让面板去访问内网。
var pushEndpointRe = regexp.MustCompile(`^https://(fcm\.googleapis\.com|updates\.push\.services\.mozilla\.com|(?:[a-z0-9-]+\.)*push\.apple\.com|(?:[a-z0-9-]+\.)*notify\.windows\.com)/[!-~]{8,900}$`)

const (
	vapidSecret = "notify/vapid"
	// vapidContact 是推送服务要求带上的联系地址。用项目主页，不把面板自己的域名告诉推送服务。
	vapidContact = "https://github.com/tsienwan/hostower"
	pushTTL      = 24 * time.Hour
	pushMaxBody  = 3000 // 明文的上限：各家推送服务只保证收 4 KB
)

var b64url = base64.RawURLEncoding

func pushSub(endpoint string) string {
	sum := sha256.Sum256([]byte(endpoint))
	return hex.EncodeToString(sum[:8])
}

func validatePush(c *Channel, sec *Secret) error {
	c.Telegram, c.Email = nil, nil
	if !okURL(sec.Endpoint, pushEndpointRe) {
		return errors.New("不认识这个浏览器的推送服务")
	}
	pub, err1 := b64url.DecodeString(strings.TrimRight(sec.P256dh, "="))
	auth, err2 := b64url.DecodeString(strings.TrimRight(sec.Auth, "="))
	if err1 != nil || err2 != nil || len(auth) != 16 {
		return errors.New("浏览器给的推送密钥不对")
	}
	if _, err := ecdh.P256().NewPublicKey(pub); err != nil {
		return errors.New("浏览器给的推送密钥不对")
	}
	u, err := url.Parse(sec.Endpoint)
	if err != nil {
		return errors.New("不认识这个浏览器的推送服务")
	}
	c.WebPush = &WebPushConf{Sub: pushSub(sec.Endpoint), Service: u.Hostname()}
	return nil
}

// vapidKey 取出面板的签名密钥，没有就生成一对。
func (h *Hub) vapidKey() (*ecdsa.PrivateKey, error) {
	h.vapidMu.Lock()
	defer h.vapidMu.Unlock()
	if raw, err := h.secrets.Get(vapidSecret); err == nil {
		k, err := x509.ParseECPrivateKey(raw)
		if err != nil {
			return nil, errors.New("推送用的签名密钥已损坏")
		}
		return k, nil
	}
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	raw, err := x509.MarshalECPrivateKey(k)
	if err != nil {
		return nil, err
	}
	return k, h.secrets.Put(vapidSecret, raw)
}

// PushKey 返回浏览器打开推送时要的公钥。
func (h *Hub) PushKey() (string, error) {
	if !h.secrets.Available() {
		return "", errors.New("没有配置主密钥，不能保存通知渠道的令牌和密码")
	}
	k, err := h.vapidKey()
	if err != nil {
		return "", err
	}
	pub, err := k.PublicKey.Bytes()
	if err != nil {
		return "", err
	}
	return b64url.EncodeToString(pub), nil
}

// vapidHeader 签一个 12 小时有效、只对这个推送服务有效的凭证。
func vapidHeader(k *ecdsa.PrivateKey, endpoint string, now time.Time) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", err
	}
	claims, _ := json.Marshal(map[string]any{"aud": u.Scheme + "://" + u.Host, "exp": now.Add(12 * time.Hour).Unix(), "sub": vapidContact})
	body := b64url.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`)) + "." + b64url.EncodeToString(claims)
	sum := sha256.Sum256([]byte(body))
	r, s, err := ecdsa.Sign(rand.Reader, k, sum[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	pub, err := k.PublicKey.Bytes()
	if err != nil {
		return "", err
	}
	return "vapid t=" + body + "." + b64url.EncodeToString(sig) + ", k=" + b64url.EncodeToString(pub), nil
}

// encryptPush 按 RFC 8291 加密：只有收通知的那个浏览器解得开。local 和 salt 每条通知都重新生成。
func encryptPush(plain, uaPub, auth, salt []byte, local *ecdh.PrivateKey) ([]byte, error) {
	remote, err := ecdh.P256().NewPublicKey(uaPub)
	if err != nil {
		return nil, err
	}
	shared, err := local.ECDH(remote)
	if err != nil {
		return nil, err
	}
	localPub := local.PublicKey().Bytes()
	ikm, err := hkdf.Key(sha256.New, shared, auth, "WebPush: info\x00"+string(uaPub)+string(localPub), 32)
	if err != nil {
		return nil, err
	}
	cek, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	out := append([]byte{}, salt...)
	out = binary.BigEndian.AppendUint32(out, 4096)
	out = append(out, byte(len(localPub)))
	out = append(out, localPub...)
	return gcm.Seal(out, nonce, append(append([]byte{}, plain...), 2), nil), nil
}

// pushPayload 是送到浏览器里的内容，由 web/public/sw.js 显示。
type pushPayload struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	Link  string `json:"link"`
	Tag   string `json:"tag"`
	// Keep 表示通知一直留着，直到点开或划掉。
	Keep bool `json:"keep,omitempty"`
}

func pushMessage(lang string, m Message) []byte {
	title, body := m.Text(lang, "")
	if m.Severity == Crit || m.Severity == Warn {
		title = icons[m.Severity] + " " + title
	}
	p := pushPayload{Title: clip(title, 120), Body: body, Link: m.Link, Tag: m.Event + m.Link, Keep: m.Event == "approval.pending" || m.Severity == Crit}
	if m.Event == "test" {
		p.Tag = "test"
	}
	raw, _ := json.Marshal(p)
	for r := []rune(body); len(raw) > pushMaxBody && len(r) > 0; raw, _ = json.Marshal(p) {
		r = r[:len(r)*3/4]
		p.Body = string(r) + "…"
	}
	return raw
}

func (h *Hub) sendWebPush(ctx context.Context, sec Secret, ch *Channel, m Message) error {
	key, err := h.vapidKey()
	if err != nil {
		return err
	}
	uaPub, err1 := b64url.DecodeString(strings.TrimRight(sec.P256dh, "="))
	auth, err2 := b64url.DecodeString(strings.TrimRight(sec.Auth, "="))
	if err1 != nil || err2 != nil {
		return errors.New("浏览器给的推送密钥不对")
	}
	local, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	salt := make([]byte, 16)
	rand.Read(salt)
	body, err := encryptPush(pushMessage(ch.Lang, m), uaPub, auth, salt, local)
	if err != nil {
		return err
	}
	cred, err := vapidHeader(key, sec.Endpoint, time.Now())
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", sec.Endpoint, bytes.NewReader(body))
	if err != nil {
		return errors.New("不认识这个浏览器的推送服务")
	}
	req.Header.Set("Authorization", cred)
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("TTL", fmt.Sprint(int(pushTTL/time.Second)))
	req.Header.Set("Urgency", map[bool]string{true: "high", false: "normal"}[m.Event == "approval.pending" || m.Event == "test" || m.Severity == Crit])
	req.Header.Set("User-Agent", "hostower-notify")
	resp, err := httpClient.Do(req)
	if err != nil {
		// 错误信息里带着完整的推送地址（它就是凭据），只留下原因。
		var ue *url.Error
		if errors.As(err, &ue) {
			return fmt.Errorf("连接失败：%v", ue.Err)
		}
		return errors.New("连接失败")
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
	switch {
	case resp.StatusCode/100 == 2:
		return nil
	case resp.StatusCode == 404 || resp.StatusCode == 410:
		return errPushGone
	}
	return fmt.Errorf("对方返回 %d：%s", resp.StatusCode, clip(string(out), 200))
}

// errPushGone：浏览器关了通知、清了网站数据或者卸载了，这个地址永远不会再有用。
var errPushGone = errors.New("这台设备的推送已经失效（关了通知权限或清了网站数据）：在那台设备上重新添加一次，或者删掉这个渠道")
