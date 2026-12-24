// Package hostalias 记主机的别名：给外面看的名字（Aleph、通知、聊天机器人、监控）。
//
// 主机的真名仍然是唯一的标识：接口、地址、存储的键、命令、审批和审计用的都是真名，别名只在往外显示的那一步换上。
// 别名是所有者自己填的，存在面板的数据库里；配置文件里的主机和内置的本机同样能设。整份记在内存里，查一次不碰数据库。
package hostalias

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/tsienwan/hostower/internal/i18n"
)

// MaxLen 是别名最长多少个字。
const MaxLen = 32

// Book 是全部主机的别名。空指针也能用：等于谁都没有别名。
type Book struct {
	db    *sql.DB
	hosts func() []string // 现在有哪些主机（真名）

	edit sync.Mutex // 一次只改一个：查重和保存之间不能插进别的改动
	mu   sync.RWMutex
	by   map[string]string // 真名 → 别名
}

// New 读出已有的别名。hosts 返回清单里现在有哪些主机。
func New(db *sql.DB, hosts func() []string) (*Book, error) {
	rows, err := db.Query(`SELECT host, alias FROM host_aliases`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	b := &Book{db: db, hosts: hosts, by: map[string]string{}}
	for rows.Next() {
		var host, alias string
		if err := rows.Scan(&host, &alias); err != nil {
			return nil, err
		}
		b.by[host] = alias
	}
	return b, rows.Err()
}

const brailleBlank = '\u2800' // 盲文空白：画出来是空的，却不算空格

// Clean 去掉首尾空白并校验；连着的空格并成一个。看不见的字符（零宽、方向控制、填充）不收。
// 变体选择符也看不见，但“🖥️”这样的图标里就带着它，所以收下，到查重时再不算数（见 plain）。
func Clean(alias string) (string, error) {
	alias = strings.TrimSpace(alias)
	if strings.ContainsFunc(alias, func(r rune) bool {
		return unicode.IsControl(r) || r == brailleBlank || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp, unicode.Other_Default_Ignorable_Code_Point)
	}) || alias != "" && plain(alias) == "" {
		return "", errors.New("别名里不能有换行、控制字符和看不见的字符")
	}
	alias = strings.Join(strings.Fields(alias), " ")
	if len([]rune(alias)) > MaxLen {
		return "", fmt.Errorf("别名最长 %d 个字", MaxLen)
	}
	return alias, nil
}

// plain 把名字换成查重用的样子：去掉变体选择符和多余的空格，全角换成半角，各种横线都换成“-”。只用来比较，存的和显示的仍是原来填的。
// 防的是从别处粘贴时带进来的这些字符；不同文字里长得像的字母不管。
func plain(name string) string {
	return strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		switch {
		case unicode.Is(unicode.Variation_Selector, r):
			return -1
		case unicode.Is(unicode.Pd, r), r == '\u2212': // 减号
			return '-'
		case r >= '！' && r <= '～':
			return r - '！' + '!'
		}
		return r
	}, name)), " ")
}

// alike 报告两个名字看上去是不是同一个（也不分大小写）。
func alike(a, b string) bool { return strings.EqualFold(plain(a), plain(b)) }

// Of 返回一台主机的别名，没设过是空的。
// 配置文件里后来加了一台和它同名的主机时不作数：两台机器不能显示成同一个名字。
func (b *Book) Of(host string) string {
	if b == nil {
		return ""
	}
	b.mu.RLock()
	alias := b.by[host]
	b.mu.RUnlock()
	if alias == "" || b.named(alias, host) != "" {
		return ""
	}
	return alias
}

// Show 是一台主机对外显示的名字：有别名就是别名，没有就是真名。
func (b *Book) Show(host string) string {
	if a := b.Of(host); a != "" {
		return a
	}
	return host
}

// Full 写成“别名（真名）”，没有别名就是真名。要人批准的地方用它：得认得清是哪一台。
func (b *Book) Full(lang, host string) string {
	if a := b.Of(host); a != "" {
		return i18n.T(lang, "{alias}（{host}）", "alias", a, "host", host)
	}
	return host
}

// Pick 从这些主机里挑出设了别名的。没有就是空的，不是 nil。
func (b *Book) Pick(hosts []string) map[string]string {
	out := map[string]string{}
	for _, h := range hosts {
		if a := b.Of(h); a != "" {
			out[h] = a
		}
	}
	return out
}

// Owner 返回这个别名是哪台主机的（看上去一样就算，见 alike），没有就是空的。清单里已经没有的主机不算。
func (b *Book) Owner(alias string) string {
	if b == nil {
		return ""
	}
	for _, h := range b.hosts() {
		if a := b.Of(h); a != "" && alike(a, alias) {
			return h
		}
	}
	return ""
}

// named 返回真名和 name 看上去一样的主机，except 除外。
func (b *Book) named(name, except string) string {
	for _, h := range b.hosts() {
		if h != except && alike(h, name) {
			return h
		}
	}
	return ""
}

// Cut 从一段文字的开头认出一台主机（后面跟着逗号、空格，或者就到这里为止），返回它的真名和剩下的部分。
// 先认真名，再认别名（不分大小写，几个都对得上时取最长的）：别名里可以有空格，不能只按空格去切。
func (b *Book) Cut(s string) (host, rest string, ok bool) {
	if b == nil {
		return "", s, false
	}
	word := s
	if i := strings.IndexAny(s, ", "); i >= 0 {
		word = s[:i]
	}
	hosts, rs, best := b.hosts(), []rune(s), 0
	for _, h := range hosts {
		if h == word {
			return h, s[len(word):], true
		}
	}
	for _, h := range hosts {
		n := len([]rune(b.Of(h)))
		if n > best && n <= len(rs) && strings.EqualFold(string(rs[:n]), b.Of(h)) && (n == len(rs) || rs[n] == ' ' || rs[n] == ',') {
			host, best = h, n
		}
	}
	return host, string(rs[best:]), best > 0
}

// Free 报告一个名字能不能给一台新主机用：和已有主机的别名一样时不行，不然会认错机器。
func (b *Book) Free(name string) error {
	if h := b.Owner(name); h != "" {
		return fmt.Errorf("主机 %s 的别名就是 %s，新主机换一个名字，或者先改掉那个别名", h, b.Of(h))
	}
	return nil
}

// ErrStore 表示名字没问题，是没存下来。
var ErrStore = errors.New("保存失败")

// Set 设置一台主机的别名，alias 为空（或就是它的真名）是去掉。改之前先调 record 记下来，它出错就不改；没有变化时什么都不做。
// 返回保存后的别名。
func (b *Book) Set(ctx context.Context, host, alias string, record func(old, now string) error) (string, error) {
	alias, err := Clean(alias)
	if err != nil {
		return "", err
	}
	if alias == host {
		alias = ""
	}
	b.edit.Lock()
	defer b.edit.Unlock()
	if alias != "" {
		if h := b.named(alias, host); h != "" {
			return "", fmt.Errorf("已经有一台主机叫 %s，换一个别名", h)
		}
		if h := b.Owner(alias); h != "" && h != host {
			return "", fmt.Errorf("主机 %s 已经用了这个别名，换一个", h)
		}
	}
	gone := []string{host}
	b.mu.RLock()
	old := b.by[host]
	for h, a := range b.by {
		// 查过重名还占着这个名字的，只会是从配置文件里去掉了的主机：让出来，免得它哪天回来时两台重名。
		if alias != "" && h != host && alike(a, alias) {
			gone = append(gone, h)
		}
	}
	b.mu.RUnlock()
	if alias == old {
		return alias, nil
	}
	if err := record(old, alias); err != nil {
		return "", err
	}
	if err := b.save(ctx, gone, host, alias); err != nil {
		return "", fmt.Errorf("%w：%v", ErrStore, err)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, h := range gone {
		delete(b.by, h)
	}
	if alias != "" {
		b.by[host] = alias
	}
	return alias, nil
}

func (b *Book) save(ctx context.Context, gone []string, host, alias string) error {
	tx, err := b.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, h := range gone {
		if _, err := tx.ExecContext(ctx, `DELETE FROM host_aliases WHERE host = ?`, h); err != nil {
			return err
		}
	}
	if alias != "" {
		if _, err := tx.ExecContext(ctx, `INSERT INTO host_aliases (host, alias, updated_at) VALUES (?, ?, ?)`,
			host, alias, time.Now().UTC().Format(time.RFC3339)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Drop 忘掉一台已经删除的主机（数据库里的那一行由调用方删）。
func (b *Book) Drop(host string) {
	if b == nil {
		return
	}
	b.mu.Lock()
	delete(b.by, host)
	b.mu.Unlock()
}
