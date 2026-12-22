package notify

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tsienwan/hostower/internal/i18n"
)

func dec(t *testing.T, s string) []byte {
	t.Helper()
	b, err := b64url.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// RFC 8291 附录 A 的例子：同样的密钥和盐，加密出来要一字不差。
func TestPushVector(t *testing.T) {
	local, err := ecdh.P256().NewPrivateKey(dec(t, "yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"))
	if err != nil {
		t.Fatal(err)
	}
	out, err := encryptPush([]byte("When I grow up, I want to be a watermelon"),
		dec(t, "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4"),
		dec(t, "BTBZMqHH6r4Tts7J_aSIgg"), dec(t, "DGv6ra1nlYgDCS1FRnbzlw"), local)
	if err != nil {
		t.Fatal(err)
	}
	const want = "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPTpK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN"
	if got := b64url.EncodeToString(out); got != want {
		t.Fatalf("和 RFC 的结果不一样：\n%s\n%s", got, want)
	}
}

// 走一遍：打开推送 → 存成渠道 → 假的推送服务收到加密内容，浏览器那边解得开、签名对得上。
func TestWebPush(t *testing.T) {
	ua, _ := ecdh.P256().GenerateKey(rand.Reader)
	auth := make([]byte, 16)
	rand.Read(auth)
	var got *http.Request
	var body []byte
	status := 201
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		body, _ = io.ReadAll(r.Body)
		w.WriteHeader(status)
	}))
	defer srv.Close()
	allowTestURL = func(u string) bool { return strings.HasPrefix(u, srv.URL) }
	defer func() { allowTestURL = nil }()

	h := newHub(t)
	key, err := h.PushKey()
	if err != nil {
		t.Fatal(err)
	}
	if again, _ := h.PushKey(); again != key {
		t.Fatal("签名密钥应该只生成一次")
	}
	sec := Secret{Endpoint: srv.URL + "/push/abcdefgh", P256dh: b64url.EncodeToString(ua.PublicKey().Bytes()), Auth: b64url.EncodeToString(auth)}
	c, err := h.Save(Channel{Name: "手机", Kind: "webpush", Lang: "en", Enabled: true, Events: []string{"approval.pending"}}, sec)
	if err != nil {
		t.Fatal(err)
	}
	// 同一台设备再打开一次：改的是原来那个，不会多出一个。
	c2, err := h.Save(Channel{Name: "新名字", Kind: "webpush", Lang: "en", Enabled: true, Events: []string{"approval.pending"}}, sec)
	if err != nil || c2.ID != c.ID {
		t.Fatalf("同一台设备应该只有一个渠道：%v", err)
	}
	list, _ := h.Channels()
	raw, _ := json.Marshal(list)
	if len(list) != 1 || list[0].WebPush == nil || list[0].WebPush.Sub == "" || strings.Contains(string(raw), "abcdefgh") {
		t.Fatalf("列表里只应该有指纹，不能有推送地址：%s", raw)
	}

	m := Message{Event: "approval.pending", Severity: Warn, Title: i18n.Tx("Hostower 测试通知"), Link: "/requests/rq_1", Fields: []Field{f(i18n.Tx("说明"), strings.Repeat("很长", 4000))}}
	if err := h.deliver(context.Background(), c2, m); err != nil {
		t.Fatal(err)
	}
	if got.Header.Get("Content-Encoding") != "aes128gcm" || got.Header.Get("Urgency") != "high" || got.Header.Get("TTL") == "" || len(body) > 4096 {
		t.Fatalf("请求头不对：%v，长度 %d", got.Header, len(body))
	}
	// 浏览器那边解密。
	salt, pub, sealed := body[:16], body[21:21+65], body[21+65:]
	remote, _ := ecdh.P256().NewPublicKey(pub)
	shared, _ := ua.ECDH(remote)
	ikm, _ := hkdf.Key(sha256.New, shared, auth, "WebPush: info\x00"+string(ua.PublicKey().Bytes())+string(pub), 32)
	cek, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	nonce, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	block, _ := aes.NewCipher(cek)
	gcm, _ := cipher.NewGCM(block)
	plain, err := gcm.Open(nil, nonce, sealed, nil)
	if err != nil {
		t.Fatal(err)
	}
	var p pushPayload
	if err := json.Unmarshal(plain[:len(plain)-1], &p); err != nil || p.Link != "/requests/rq_1" || !p.Keep || !strings.HasSuffix(p.Body, "…") {
		t.Fatalf("内容不对：%v %+v", err, p)
	}
	// VAPID 签名用页面拿到的那把公钥核对。
	cred := strings.TrimPrefix(got.Header.Get("Authorization"), "vapid t=")
	jwt, k, _ := strings.Cut(cred, ", k=")
	if k != key {
		t.Fatal("签名密钥和页面拿到的不是同一把")
	}
	parts := strings.Split(jwt, ".")
	pk, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), dec(t, k))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	sig := dec(t, parts[2])
	if !ecdsa.Verify(pk, sum[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		t.Fatal("VAPID 签名不对")
	}
	if claims := string(dec(t, parts[1])); !strings.Contains(claims, srv.URL) || strings.Contains(claims, "hostower.example.com") {
		t.Fatalf("凭证里应该是推送服务的地址，不能有面板的域名：%s", claims)
	}

	status = 410
	if err := h.deliver(context.Background(), c2, m); err != errPushGone {
		t.Fatalf("失效的订阅要说清楚：%v", err)
	}
}

func TestPushEndpoints(t *testing.T) {
	for u, ok := range map[string]bool{
		"https://fcm.googleapis.com/fcm/send/abcdefgh:APA91b":           true,
		"https://web.push.apple.com/QGrPoUzx3abcdefgh":                  true,
		"https://updates.push.services.mozilla.com/wpush/v2/gAAAAABk":   true,
		"https://wns2-par02p.notify.windows.com/w/?token=BQYAAAabcdefg": true,
		"http://fcm.googleapis.com/fcm/send/abcdefgh":                   false,
		"https://fcm.googleapis.com.example.com/fcm/send/abcdefgh":      false,
		"https://evilpush.apple.com/abcdefghijk":                        false,
		"https://192.0.2.1/fcm/send/abcdefgh":                           false,
		"https://fcm.googleapis.com@192.0.2.1/abcdefgh":                 false,
	} {
		if pushEndpointRe.MatchString(u) != ok {
			t.Errorf("%s：应为 %v", u, ok)
		}
	}
	h := newHub(t)
	if _, err := h.Save(Channel{Name: "x", Kind: "webpush"}, Secret{Endpoint: "https://web.push.apple.com/abcdefghijk", P256dh: "AAAA", Auth: "AAAA"}); err == nil {
		t.Error("密钥不对应该拒绝")
	}
}
