// Package hostbill 记每台主机的服务商、到期日和费用：都是所有者自己填的资料，存在面板的数据库里，
// 不碰主机，也不去服务商那边查。配置文件里的主机同样能填。
package hostbill

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Info 是一台主机的资料。没填的是空字符串。
type Info struct {
	Provider string `json:"provider"`
	Expires  string `json:"expires"`  // 到期日，YYYY-MM-DD
	Cycle    string `json:"cycle"`    // 续费周期：month | quarter | half | year | none（不续）
	Price    string `json:"price"`    // 每个周期的价格，最多两位小数
	Currency string `json:"currency"` // ISO 4217 代码
	Note     string `json:"note"`
	URL      string `json:"url"` // 续费页面，只许 https
	// Days 是离到期还有几天（今天到期是 0，过期是负数），按面板所在机器的日期算；没填到期日就没有。
	Days *int `json:"days,omitempty"`
	// Soon 是快到期了（或已经过期），总览上要提示。
	Soon bool `json:"soon,omitempty"`

	// day 是所有者填的到期日是几号：31 号的主机续到 2 月会变成 28 号，再续要回到 31 号。
	day int
}

// Months 是一个周期有几个月；none 是 0。
var Months = map[string]int{"month": 1, "quarter": 3, "half": 6, "year": 12, "none": 0}

const layout = "2006-01-02"

var (
	priceRe    = regexp.MustCompile(`^[0-9]{1,9}(\.[0-9]{1,2})?$`)
	currencyRe = regexp.MustCompile(`^[A-Z]{3}$`)
)

// empty 报告是不是什么都没填。
func (i Info) empty() bool {
	return i.Provider == "" && i.Expires == "" && i.Price == "" && i.Note == "" && i.URL == ""
}

// Clean 去掉首尾空白并校验。
func (i Info) Clean() (Info, error) {
	for _, p := range []*string{&i.Provider, &i.Expires, &i.Cycle, &i.Price, &i.Currency, &i.Note, &i.URL} {
		*p = strings.TrimSpace(*p)
	}
	ctrl := func(s string) bool {
		return strings.ContainsFunc(s, func(r rune) bool { return unicode.IsControl(r) && r != '\n' })
	}
	if len([]rune(i.Provider)) > 60 || ctrl(i.Provider) || strings.Contains(i.Provider, "\n") {
		return i, errors.New("服务商最长 60 个字")
	}
	if len([]rune(i.Note)) > 500 || ctrl(i.Note) {
		return i, errors.New("备注最长 500 个字")
	}
	if i.Expires != "" {
		t, err := time.Parse(layout, i.Expires)
		if err != nil || t.Year() < 2000 || t.Year() > 2100 {
			return i, errors.New("到期日不合法")
		}
	}
	if _, ok := Months[i.Cycle]; !ok {
		return i, errors.New("续费周期不合法")
	}
	if i.Price == "" {
		i.Currency = ""
	} else if !priceRe.MatchString(i.Price) {
		return i, errors.New("价格只能是数字，最多两位小数")
	} else if !currencyRe.MatchString(i.Currency) {
		return i, errors.New("币种要用三个字母的代码，比如 USD")
	}
	if i.URL != "" {
		u, err := url.Parse(i.URL)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || len(i.URL) > 500 || strings.ContainsFunc(i.URL, unicode.IsSpace) {
			return i, errors.New("续费页面要填 https:// 开头的地址")
		}
	}
	return i, nil
}

// window 是剩几天开始提醒：30 天；按月续费的从 7 天开始，不然刚续完就又在提醒。
func (i Info) window() int {
	if i.Cycle == "month" {
		return 7
	}
	return 30
}

// daysLeft 是 now 那一天离到期日还有几天。
func daysLeft(expires string, now time.Time) (int, bool) {
	t, err := time.Parse(layout, expires)
	if err != nil {
		return 0, false
	}
	y, m, d := now.Date()
	return int(t.Sub(time.Date(y, m, d, 0, 0, 0, 0, time.UTC)).Hours() / 24), true
}

// next 是续一次费之后的到期日：往后推一个周期；早就过期的，一直推到今天之后。
func (i Info) next(now time.Time) (string, error) {
	n := Months[i.Cycle]
	t, err := time.Parse(layout, i.Expires)
	if err != nil {
		return "", errors.New("还没有填到期日")
	}
	if n == 0 {
		return "", errors.New("这台主机填的是不续费")
	}
	for k := 1; ; k++ {
		first := time.Date(t.Year(), t.Month()+time.Month(k*n), 1, 0, 0, 0, 0, time.UTC)
		last := first.AddDate(0, 1, -1).Day()
		at := first.AddDate(0, 0, min(max(i.day, t.Day()), last)-1).Format(layout)
		if d, _ := daysLeft(at, now); d > 0 {
			return at, nil
		}
	}
}

// All 返回每台填过资料的主机。
func All(ctx context.Context, db *sql.DB, now time.Time) (map[string]Info, error) {
	rows, err := db.QueryContext(ctx, `SELECT host, provider, expires, day, cycle, price, currency, note, url FROM host_billing`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]Info{}
	for rows.Next() {
		var host string
		var i Info
		var price sql.NullInt64
		if err := rows.Scan(&host, &i.Provider, &i.Expires, &i.day, &i.Cycle, &price, &i.Currency, &i.Note, &i.URL); err != nil {
			return nil, err
		}
		if price.Valid {
			i.Price = strconv.FormatInt(price.Int64/100, 10)
			if c := price.Int64 % 100; c != 0 {
				i.Price += fmt.Sprintf(".%02d", c)
			}
		}
		if d, ok := daysLeft(i.Expires, now); ok {
			i.Days, i.Soon = &d, d <= i.window()
		}
		out[host] = i
	}
	return out, rows.Err()
}

// Save 存一台主机的资料；什么都没填就删掉那一行。
func Save(ctx context.Context, db *sql.DB, host string, i Info) error {
	i, err := i.Clean()
	if err != nil {
		return err
	}
	if i.empty() {
		_, err := db.ExecContext(ctx, `DELETE FROM host_billing WHERE host = ?`, host)
		return err
	}
	var price sql.NullInt64
	if i.Price != "" {
		whole, frac, _ := strings.Cut(i.Price, ".")
		n, _ := strconv.ParseInt(whole+(frac + "00")[:2], 10, 64)
		price = sql.NullInt64{Int64: n, Valid: true}
	}
	day := 0
	if t, err := time.Parse(layout, i.Expires); err == nil {
		day = t.Day()
	}
	// 到期日没变（只改了别的）时，保留原来记着的是几号。
	_, err = db.ExecContext(ctx, `INSERT INTO host_billing (host, provider, expires, day, cycle, price, currency, note, url) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (host) DO UPDATE SET day = CASE WHEN expires = excluded.expires THEN day ELSE excluded.day END,
			provider = excluded.provider, expires = excluded.expires, cycle = excluded.cycle, price = excluded.price, currency = excluded.currency, note = excluded.note, url = excluded.url`,
		host, i.Provider, i.Expires, day, i.Cycle, price, i.Currency, i.Note, i.URL)
	return err
}

// ErrChanged 表示到期日已经不是页面上看到的那个（比如点了两次“已续费”）。
var ErrChanged = errors.New("到期日已经改过了，刷新后再看")

// Renew 把到期日按周期往后推。seen 是页面上看到的到期日，对不上就不动。返回新的到期日。
func Renew(ctx context.Context, db *sql.DB, host, seen string, now time.Time) (string, error) {
	all, err := All(ctx, db, now)
	if err != nil {
		return "", err
	}
	i := all[host]
	if i.Expires != seen {
		return "", ErrChanged
	}
	next, err := i.next(now)
	if err != nil {
		return "", err
	}
	res, err := db.ExecContext(ctx, `UPDATE host_billing SET expires = ? WHERE host = ? AND expires = ?`, next, host, seen)
	if err != nil {
		return "", err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return "", ErrChanged
	}
	return next, nil
}
