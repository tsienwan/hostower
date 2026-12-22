package auth

import (
	"database/sql"
	"errors"
	"strings"
	"time"
)

// 登录着面板的会话：设置页上能看到是哪些设备、从哪里来、什么时候登录和最近使用，可以单独退出某一个。
// 设备从浏览器自报的 User-Agent 看出来，只给人看和认“以前登录过没有”，不参与任何判断权限的地方。

const (
	// touchEvery 是会话的“最近使用”多久写一次库：不用每个请求都写。
	touchEvery = 5 * time.Minute
	// 登录过的设备和地址记多久、每种最多记几个。
	knownKeep = 180 * 24 * time.Hour
	knownMax  = 200
	uaMax     = 300
)

// Client 是一次请求来自哪里。Net 是地址所在的网段，由调用方算好；认不出地址时为空。
type Client struct {
	IP, Net, UA string
}

// SessionInfo 是一个登录着的会话。ID 只用来指认它，不能拿来登录。
type SessionInfo struct {
	ID     string `json:"id"`
	Device string `json:"device"` // 比如“Chrome · Windows”；认不出来是空
	UA     string `json:"ua"`
	IP     string `json:"ip"`     // 登录时的地址
	SeenIP string `json:"seenIp"` // 最近使用时的地址
	Method string `json:"method"`
	// 时间都是毫秒时间戳。
	CreatedAt int64 `json:"createdAt"`
	SeenAt    int64 `json:"seenAt"`
	ExpiresAt int64 `json:"expiresAt"`
	Current   bool  `json:"current"`
}

// LoginSeen 说明一次登录的设备和地址以前登录过没有。
type LoginSeen struct {
	Device               string
	NewDevice, NewSource bool
}

// ErrNoSession 表示要退出的会话已经不在了。
var ErrNoSession = errors.New("这个会话已经不在了")

// sessionID 是会话在页面上的编号：令牌摘要的前 16 位，推不出令牌。
func sessionID(tokenHash string) string { return tokenHash[:min(16, len(tokenHash))] }

func clipUA(ua string) string {
	ua = strings.ToValidUTF8(strings.TrimSpace(ua), "")
	if len(ua) > uaMax {
		ua = strings.ToValidUTF8(ua[:uaMax], "")
	}
	return ua
}

// NoteLogin 在登录成功后记下这个会话的来源，返回它的设备和地址是不是第一次出现。
func (s *Service) NoteLogin(token string, c Client) (LoginSeen, error) {
	seen := LoginSeen{Device: Device(c.UA)}
	h := hashToken(token)
	var user string
	if err := s.db.QueryRow("SELECT user_id FROM sessions WHERE token_hash = ?", h).Scan(&user); err != nil {
		return seen, err
	}
	now := time.Now().UTC()
	tx, err := s.db.Begin()
	if err != nil {
		return seen, err
	}
	defer tx.Rollback()
	if err := fillSession(tx, h, c, now); err != nil {
		return seen, err
	}
	if seen.NewDevice, err = noteKnown(tx, user, "device", seen.Device, now); err != nil {
		return seen, err
	}
	if seen.NewSource, err = noteKnown(tx, user, "net", c.Net, now); err != nil {
		return seen, err
	}
	return seen, tx.Commit()
}

func fillSession(tx *sql.Tx, tokenHash string, c Client, now time.Time) error {
	_, err := tx.Exec("UPDATE sessions SET ip = ?, ua = ?, seen_at = ?, seen_ip = ? WHERE token_hash = ?", c.IP, clipUA(c.UA), now.Format(time.RFC3339), c.IP, tokenHash)
	return err
}

// noteKnown 记下一个登录过的设备或网段，返回它是不是第一次出现；顺便丢掉太久没出现的和超出数量的。
func noteKnown(tx *sql.Tx, user, kind, value string, now time.Time) (bool, error) {
	if value == "" {
		return false, nil // 认不出来的不下结论
	}
	ms := now.UnixMilli()
	if _, err := tx.Exec("DELETE FROM login_known WHERE user_id = ? AND last_seen < ?", user, now.Add(-knownKeep).UnixMilli()); err != nil {
		return false, err
	}
	res, err := tx.Exec("UPDATE login_known SET last_seen = ? WHERE user_id = ? AND kind = ? AND value = ?", ms, user, kind, value)
	if err != nil {
		return false, err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		return false, nil
	}
	if _, err := tx.Exec("INSERT INTO login_known (user_id, kind, value, first_seen, last_seen) VALUES (?, ?, ?, ?, ?)", user, kind, value, ms, ms); err != nil {
		return false, err
	}
	_, err = tx.Exec("DELETE FROM login_known WHERE user_id = ? AND kind = ? AND value NOT IN (SELECT value FROM login_known WHERE user_id = ? AND kind = ? ORDER BY last_seen DESC, first_seen DESC LIMIT ?)",
		user, kind, user, kind, knownMax)
	return true, err
}

// Touch 更新会话的“最近使用”，5 分钟最多写一次库。
// 升级之前就登录着的会话没有来源：第一次见到时补上，并把它的设备和地址记成登录过的，不当成新设备。
func (s *Service) Touch(sess *Session, c Client) {
	now := time.Now().UTC()
	if now.Sub(sess.SeenAt) < touchEvery {
		return
	}
	sess.SeenAt = now
	tx, err := s.db.Begin()
	if err != nil {
		return
	}
	defer tx.Rollback()
	device := Device(c.UA)
	if !sess.noted {
		if fillSession(tx, sess.TokenHash, c, now) != nil {
			return
		}
		for kind, v := range map[string]string{"device": device, "net": c.Net} {
			if _, err := noteKnown(tx, sess.User.ID, kind, v, now); err != nil {
				return
			}
		}
	} else {
		if _, err := tx.Exec("UPDATE sessions SET seen_at = ?, seen_ip = ? WHERE token_hash = ?", now.Format(time.RFC3339), c.IP, sess.TokenHash); err != nil {
			return
		}
		// 一直在用的设备和地址不会过期；没登录过的地址只更新会话，不算登录过。
		if _, err := tx.Exec("UPDATE login_known SET last_seen = ? WHERE user_id = ? AND last_seen < ? AND ((kind = 'device' AND value = ?) OR (kind = 'net' AND value = ?))",
			now.UnixMilli(), sess.User.ID, now.Add(-24*time.Hour).UnixMilli(), device, c.Net); err != nil {
			return
		}
	}
	tx.Commit()
}

// Sessions 列出一个人登录着的会话，当前这个排在最前，其余按最近使用排。
func (s *Service) Sessions(cur *Session) ([]SessionInfo, error) {
	rows, err := s.db.Query(`SELECT token_hash, ip, ua, seen_ip, method, created_at, seen_at, expires_at FROM sessions
		WHERE user_id = ? AND expires_at > ? ORDER BY token_hash = ? DESC, seen_at DESC, created_at DESC`, cur.User.ID, time.Now().UTC().Format(time.RFC3339), cur.TokenHash)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SessionInfo{}
	for rows.Next() {
		var hash, created, seen, exp string
		var v SessionInfo
		if err := rows.Scan(&hash, &v.IP, &v.UA, &v.SeenIP, &v.Method, &created, &seen, &exp); err != nil {
			return nil, err
		}
		v.ID, v.Device, v.Current = sessionID(hash), Device(v.UA), hash == cur.TokenHash
		v.CreatedAt, v.SeenAt, v.ExpiresAt = stampMilli(created), stampMilli(seen), stampMilli(exp)
		out = append(out, v)
	}
	return out, rows.Err()
}

func stampMilli(s string) int64 {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return 0
	}
	return t.UnixMilli()
}

// EndSession 结束这个人的另一个会话。
func (s *Service) EndSession(cur *Session, id string) error {
	if len(id) != 16 {
		return ErrNoSession
	}
	res, err := s.db.Exec("DELETE FROM sessions WHERE user_id = ? AND substr(token_hash, 1, 16) = ? AND token_hash <> ?", cur.User.ID, id, cur.TokenHash)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNoSession
	}
	return nil
}

// Device 从 User-Agent 看出浏览器和系统，比如“Chrome · Windows”。不带版本号：升级浏览器不算换设备。都认不出来时返回空。
func Device(ua string) string {
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(ua, w) {
				return true
			}
		}
		return false
	}
	// 顺序有讲究：很多浏览器的 User-Agent 里也写着 Chrome 和 Safari。
	browser := ""
	switch {
	case has("Edg/", "EdgA/", "EdgiOS/"):
		browser = "Edge"
	case has("OPR/", "OPiOS/", "Opera"):
		browser = "Opera"
	case has("SamsungBrowser/"):
		browser = "Samsung Internet"
	case has("MicroMessenger/"):
		browser = "WeChat"
	case has("Firefox/", "FxiOS/"):
		browser = "Firefox"
	case has("Chrome/", "CriOS/", "Chromium/"):
		browser = "Chrome"
	case has("Safari/") && has("Version/"):
		browser = "Safari"
	case has("curl/"):
		browser = "curl"
	}
	system := ""
	switch {
	case has("iPhone", "iPod"):
		system = "iPhone"
	case has("iPad"):
		system = "iPad"
	case has("Android"):
		system = "Android"
	case has("Windows"):
		system = "Windows"
	case has("CrOS"):
		system = "ChromeOS"
	case has("Macintosh", "Mac OS X"):
		system = "macOS"
	case has("Linux", "X11"):
		system = "Linux"
	}
	switch {
	case browser == "":
		return system
	case system == "":
		return browser
	}
	return browser + " · " + system
}
