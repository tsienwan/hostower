package risk

import "strings"

// 判级时最容易看走眼的是选项：`docker compose -p ps down -v` 里的 ps 是 -p 的值，不是子命令。
// 这里按“每个命令认得哪些选项”来拆参数，认不出的选项一律标出来，调用方不能再把这条命令算成只读。

// optSpec 写明一个命令认得的选项。没写进来的都算不认识。
type optSpec struct {
	flags string          // 不带值的短选项字母
	vals  string          // 带值的短选项字母（值紧跟着写，或者是下一个参数）
	opt   string          // 值可有可无、只能紧跟着写的短选项字母（date -Iseconds）
	long  map[string]bool // 不带值，或者只能用 = 带值的长选项
	longV map[string]bool // 带值的长选项
}

func spec(flags, vals, long, longV string) *optSpec {
	return &optSpec{flags: flags, vals: vals, long: set(long), longV: set(longV)}
}

func (s *optSpec) optional(letters string) *optSpec { s.opt = letters; return s }

// option 是认出来的一个选项：短选项的 name 是一个字母，长选项是去掉 -- 的名字。
type option struct {
	name string
	val  word
}

type parsedArgs struct {
	opts    []option
	pos     []word
	unknown bool // 有不认识的选项
	dynamic bool // 有看不出是不是选项的参数（来自变量，或者会被拆成好几个）
}

// ok 报告是不是每个参数都看明白了。
func (p *parsedArgs) ok() bool { return !p.unknown && !p.dynamic }

func (p *parsedArgs) has(names ...string) bool {
	for _, o := range p.opts {
		for _, n := range names {
			if o.name == n {
				return true
			}
		}
	}
	return false
}

func (p *parsedArgs) values(names ...string) []word {
	var out []word
	for _, o := range p.opts {
		for _, n := range names {
			if o.name == n {
				out = append(out, o.val)
			}
		}
	}
	return out
}

func (p *parsedArgs) text(i int) string {
	if i < len(p.pos) {
		return p.pos[i].text
	}
	return ""
}

// maybeOption 报告一个参数展开之后会不会变成选项：没加引号的变量会被拆开，整个来自变量的可以是任何东西。
func maybeOption(w word) bool {
	return !w.static && (w.split || strings.HasPrefix(w.text, "$"))
}

// parseArgs 按选项表拆参数。permute 为真时选项可以写在位置参数后面（多数 GNU 程序）；
// 为假时遇到第一个位置参数就停，后面的原样放进 pos（带子命令的程序、包装命令）。
func parseArgs(args []word, s *optSpec, permute bool) parsedArgs {
	var p parsedArgs
	value := func(i *int) word {
		if *i+1 >= len(args) {
			return word{static: true}
		}
		*i++
		if v := args[*i]; !v.static && v.split {
			p.dynamic = true
		}
		return args[*i]
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		t := a.text
		if t == "--" && a.static {
			p.pos = append(p.pos, args[i+1:]...)
			return p
		}
		if len(t) < 2 || t[0] != '-' {
			if maybeOption(a) {
				p.dynamic = true
			}
			p.pos = append(p.pos, a)
			if !permute {
				p.pos = append(p.pos, args[i+1:]...)
				return p
			}
			continue
		}
		if !a.static && a.split {
			p.dynamic = true
		}
		if strings.HasPrefix(t, "--") {
			name, val, eq := strings.Cut(t[2:], "=")
			o := option{name: name, val: word{text: val, static: a.static}}
			switch {
			case s.longV[name]:
				if !eq {
					o.val = value(&i)
				}
			case !s.long[name]:
				p.unknown = true
			}
			p.opts = append(p.opts, o)
			continue
		}
		for k := 1; k < len(t); k++ {
			ch := t[k : k+1]
			o := option{name: ch}
			switch {
			case strings.Contains(s.flags, ch):
			case strings.Contains(s.vals, ch):
				if k+1 < len(t) {
					o.val = word{text: strings.TrimPrefix(t[k+1:], "="), static: a.static, glob: a.glob}
				} else {
					o.val = value(&i)
				}
				k = len(t)
			case strings.Contains(s.opt, ch):
				o.val = word{text: t[k+1:], static: a.static}
				k = len(t)
			default:
				p.unknown = true
			}
			p.opts = append(p.opts, o)
		}
	}
	return p
}

// abbr 报告有没有写某个长选项，GNU 程序认的缩写（--rot 等于 --rotate）也算。只用来加严。
func (c *command) abbr(longs ...string) bool {
	for _, a := range c.args {
		if !strings.HasPrefix(a.text, "--") {
			continue
		}
		name, _, _ := strings.Cut(a.text[2:], "=")
		if name == "" {
			continue
		}
		for _, l := range longs {
			if strings.HasPrefix(l, name) {
				return true
			}
		}
	}
	return false
}

func texts(ws []word) []string {
	out := make([]string, len(ws))
	for i, w := range ws {
		out[i] = w.text
	}
	return out
}
