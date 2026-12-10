// Package cron 解析五段式的 cron 表达式（分 时 日 月 周），并算出下一次触发的时间。
//
// 每一段可以写 *、数字、a-b 的范围、用逗号分开的列表，以及 */n 或 a-b/n 的步长。周里 0 和 7 都是周日。
// 日和周都不是 * 时，满足其中一个就触发（和传统的 cron 一样）。不支持名字（JAN、MON）、@daily 这类写法和秒。
package cron

import (
	"errors"
	"strconv"
	"strings"
	"time"
)

// Spec 是解析好的表达式。
type Spec struct {
	min, hour, dom, month, dow uint64
	domAny, dowAny             bool
}

// ErrSyntax 表示表达式写得不对。
var ErrSyntax = errors.New("cron 表达式写得不对：要写成“分 时 日 月 周”五段，比如 30 3 * * *")

// Parse 解析一个五段式表达式。
func Parse(s string) (Spec, error) {
	f := strings.Fields(s)
	if len(f) != 5 {
		return Spec{}, ErrSyntax
	}
	var sp Spec
	var err error
	if sp.min, _, err = field(f[0], 0, 59); err != nil {
		return Spec{}, err
	}
	if sp.hour, _, err = field(f[1], 0, 23); err != nil {
		return Spec{}, err
	}
	if sp.dom, sp.domAny, err = field(f[2], 1, 31); err != nil {
		return Spec{}, err
	}
	if sp.month, _, err = field(f[3], 1, 12); err != nil {
		return Spec{}, err
	}
	if sp.dow, sp.dowAny, err = field(f[4], 0, 7); err != nil {
		return Spec{}, err
	}
	if sp.dow&(1<<7) != 0 { // 7 也是周日
		sp.dow = sp.dow&^(1<<7) | 1
	}
	return sp, nil
}

// field 把一段解析成位图；any 表示这一段是 *（没有步长）。
func field(s string, lo, hi int) (bits uint64, any bool, err error) {
	for _, part := range strings.Split(s, ",") {
		step := 1
		if i := strings.IndexByte(part, '/'); i >= 0 {
			step, err = strconv.Atoi(part[i+1:])
			if err != nil || step < 1 || step > hi {
				return 0, false, ErrSyntax
			}
			part = part[:i]
		}
		a, b := lo, hi
		switch {
		case part == "*":
			if step == 1 && s == "*" {
				any = true
			}
		case strings.Contains(part, "-"):
			x, y, ok := strings.Cut(part, "-")
			a, err = strconv.Atoi(x)
			if err != nil || !ok {
				return 0, false, ErrSyntax
			}
			if b, err = strconv.Atoi(y); err != nil {
				return 0, false, ErrSyntax
			}
		default:
			if a, err = strconv.Atoi(part); err != nil {
				return 0, false, ErrSyntax
			}
			if step == 1 {
				b = a
			}
		}
		if a < lo || b > hi || a > b {
			return 0, false, ErrSyntax
		}
		for v := a; v <= b; v += step {
			bits |= 1 << uint(v)
		}
	}
	return bits, any, nil
}

// Match 报告这一分钟要不要触发（只看到分钟）。
func (sp Spec) Match(t time.Time) bool {
	if sp.min&(1<<uint(t.Minute())) == 0 || sp.hour&(1<<uint(t.Hour())) == 0 || sp.month&(1<<uint(t.Month())) == 0 {
		return false
	}
	dom := sp.dom&(1<<uint(t.Day())) != 0
	dow := sp.dow&(1<<uint(t.Weekday())) != 0
	switch {
	case sp.domAny && sp.dowAny:
		return true
	case sp.domAny:
		return dow
	case sp.dowAny:
		return dom
	}
	return dom || dow
}

// Next 返回 after 之后（不含）第一次触发的时间；五年内都不会触发（比如 2 月 31 日）时返回零值。
func (sp Spec) Next(after time.Time) time.Time {
	t := after.Truncate(time.Minute).Add(time.Minute)
	end := after.AddDate(5, 0, 0)
	for t.Before(end) {
		if sp.month&(1<<uint(t.Month())) == 0 { // 这个月不触发：跳到下个月一号
			t = time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, t.Location())
			continue
		}
		if sp.hour&(1<<uint(t.Hour())) == 0 { // 这个小时不触发：跳到下一个整点（按经过的时间走，夏令时切换时也不会卡住）
			t = t.Add(time.Duration(60-t.Minute()) * time.Minute)
			continue
		}
		if sp.Match(t) {
			return t
		}
		t = t.Add(time.Minute)
	}
	return time.Time{}
}
