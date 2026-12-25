package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

// 写法检查：某类文件里不许出现某些写法。规则写在 skill 的 rules.json 和项目的 .desk/rules.json，交付时自动检查改过的文件。
//
// 作用范围有两种：文件名符合 files，或文件里用注释标出的一段：
//
//	// hot:begin   ...   // hot:end      这一段按规则检查
//	// cold:begin  ...   // cold:end     在整份受检的文件里排除一段，例如启动时的预分配
//
// 确实要例外时，在同一行或上一行写  hot-ok: 原因 。没有原因不算。

type Forbid struct {
	Ext     []string `json:"ext"`
	Pattern string   `json:"pattern"`
	Unless  string   `json:"unless,omitempty"` // 命中的那段文字符合它就放过
	Why     string   `json:"why"`
	re, no  *regexp.Regexp
}

type Rule struct {
	ID     string   `json:"id"`
	Title  string   `json:"title"`
	Tag    string   `json:"tag"`
	Files  []string `json:"files"`
	Forbid []Forbid `json:"forbid"`
	Off    bool     `json:"off"`
}

type Hit struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Tag  string `json:"tag"`
	Why  string `json:"why"`
	Code string `json:"code"`
}

func (d *Desk) rules() []Rule {
	var out []Rule
	at := map[string]int{}
	files := []string{}
	for _, s := range d.skills {
		files = append(files, filepath.Join(s.Dir, "rules.json"))
	}
	for _, f := range append(files, filepath.Join(d.home, "rules.json")) {
		data, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var list []Rule
		if err := json.Unmarshal(trimBOM(data), &list); err != nil {
			halt("%s 写错了：%v", f, err)
		}
		for _, r := range list { // 同编号时以项目自己的为准
			if r.Tag == "" {
				r.Tag = "hot"
			}
			for i := range r.Forbid {
				b := &r.Forbid[i]
				re, err := regexp.Compile(b.Pattern)
				if err != nil {
					halt("%s 里的写法 %s 不对：%v", f, b.Pattern, err)
				}
				b.re = re
				if b.Unless != "" {
					b.no = regexp.MustCompile(b.Unless)
				}
			}
			if i, ok := at[r.ID]; ok {
				out[i] = r
			} else {
				at[r.ID] = len(out)
				out = append(out, r)
			}
		}
	}
	return out
}

func words(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(s) {
		out[w] = true
	}
	return out
}

var (
	cLike = words("rs c cc cpp h hpp inl cs js jsx mjs ts tsx go java kt swift glsl hlsl usf ush")
	hashy = words("py sh rb gd toml yaml yml")
	dashy = words("lua sql")
	raws  = regexp.MustCompile(`^b?r(#*)"`)
	cppR  = regexp.MustCompile(`^R"([^(\s]*)\(`)
)

// blank 把注释和字符串换成空格，保留行号，避免把说明文字当成代码。
func blank(src, ext string) string {
	out := []byte(src)
	word := func(i int) bool {
		return i >= 0 && (out[i] == '_' || out[i] >= '0' && out[i] <= '9' || out[i] >= 'A' && out[i] <= 'Z' || out[i] >= 'a' && out[i] <= 'z')
	}
	until := func(i int, end string) int { // 找到结束标记之后的位置
		if j := strings.Index(src[i:], end); j >= 0 {
			return i + j + len(end)
		}
		return len(src)
	}
	eol := func(i int) int {
		if j := strings.IndexByte(src[i:], '\n'); j >= 0 {
			return i + j
		}
		return len(src)
	}
	quote := func(i int, multi bool) int {
		q := src[i]
		for j := i + 1; j < len(src); j++ {
			switch {
			case src[j] == '\\':
				j++
			case src[j] == q:
				return j + 1
			case src[j] == '\n' && !multi:
				return j
			}
		}
		return len(src)
	}
	for i := 0; i < len(src); {
		end, s := i, src[i:]
		switch {
		case hashy[ext]:
			switch {
			case s[0] == '#':
				end = eol(i)
			case strings.HasPrefix(s, `"""`), strings.HasPrefix(s, `'''`):
				end = until(i+3, s[:3])
			case s[0] == '"' || s[0] == '\'':
				end = quote(i, false)
			}
		case dashy[ext]:
			switch {
			case strings.HasPrefix(s, "--[["):
				end = until(i, "]]")
			case strings.HasPrefix(s, "--"):
				end = eol(i)
			case s[0] == '"' || s[0] == '\'':
				end = quote(i, false)
			}
		default:
			switch {
			case strings.HasPrefix(s, "//"):
				end = eol(i)
			case strings.HasPrefix(s, "/*"):
				end = until(i+2, "*/")
			case ext == "rs" && (s[0] == 'r' || s[0] == 'b') && !word(i-1) && raws.MatchString(s):
				m := raws.FindStringSubmatch(s)
				end = until(i+len(m[0]), `"`+m[1])
			case s[0] == 'R' && !word(i-1) && cppR.MatchString(s):
				m := cppR.FindStringSubmatch(s)
				end = until(i+len(m[0]), ")"+m[1]+`"`)
			case s[0] == '`' && ext == "go": // Go 的反引号里没有转义
				end = until(i+1, "`")
			case s[0] == '`':
				end = quote(i, true)
			case s[0] == '"':
				end = quote(i, ext == "rs")
			case s[0] == '\'' && ext == "rs": // 生命周期 'a 不是字符
				if len(s) > 1 && s[1] == '\\' {
					end = quote(i, false)
				} else if _, n := utf8.DecodeRuneInString(s[1:]); len(s) > n+1 && s[n+1] == '\'' {
					end = i + n + 2
				}
			case s[0] == '\'' && !word(i-1):
				end = quote(i, false)
			}
		}
		if end <= i {
			i++
			continue
		}
		for ; i < end; i++ {
			if out[i] != '\n' {
				out[i] = ' '
			}
		}
	}
	return string(out)
}

// marked 返回受检的行，和标记写错的地方。
func marked(r Rule, path string, raw []string) (map[int]bool, []Hit) {
	whole := match(path, r.Files) || match(filepath.Base(path), r.Files)
	mark := regexp.MustCompile(`(?:^|\W)(` + regexp.QuoteMeta(r.Tag) + `|cold):(begin|end)\b`)
	on, wrong, part, cold := map[int]bool{}, []Hit{}, 0, 0
	bad := func(n int, why string) {
		wrong = append(wrong, Hit{path, n, r.Tag, why, shorten(raw[n-1], 120)})
	}
	for i, line := range raw {
		n := i + 1
		if m := mark.FindStringSubmatch(line); m != nil {
			switch {
			case m[1] == "cold" && m[2] == "begin":
				cold = n
			case m[1] == "cold":
				cold = 0
			case m[2] == "begin":
				part = n
			case part == 0:
				bad(n, r.Tag+":end 前面没有 "+r.Tag+":begin")
			default:
				part = 0
			}
			continue
		}
		if (whole || part > 0) && cold == 0 {
			on[n] = true
		}
	}
	if part > 0 {
		bad(part, r.Tag+":begin 没有对应的 "+r.Tag+":end")
	}
	if cold > 0 {
		bad(cold, "cold:begin 没有对应的 cold:end")
	}
	return on, wrong
}

func shorten(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) > n {
		return string(r[:n]) + "……"
	}
	return string(r)
}

func (d *Desk) lint(paths []string) (bad, waived []Hit) {
	bad, waived = []Hit{}, []Hit{}
	rules := d.rules()
	for _, path := range paths {
		ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))
		file := filepath.Join(d.root, path)
		info, err := os.Stat(file)
		if err != nil || info.IsDir() || info.Size() > 2_000_000 || !cLike[ext] && !hashy[ext] && !dashy[ext] {
			continue
		}
		var raw, code []string
		for _, r := range rules {
			var forbid []Forbid
			for _, f := range r.Forbid {
				if len(f.Ext) == 0 || words(strings.Join(f.Ext, " "))[ext] {
					forbid = append(forbid, f)
				}
			}
			if r.Off || len(forbid) == 0 {
				continue
			}
			if raw == nil {
				data, err := os.ReadFile(file)
				must(err)
				raw = strings.Split(string(data), "\n")
				code = strings.Split(blank(string(data), ext), "\n")
			}
			on, wrong := marked(r, path, raw)
			bad = append(bad, wrong...)
			ok := regexp.MustCompile(regexp.QuoteMeta(r.Tag) + `-ok:\s*(\S.{3,})`)
			for i := range raw {
				if !on[i+1] {
					continue
				}
				why := ""
				for _, f := range forbid {
					for _, m := range f.re.FindAllString(code[i], -1) {
						if f.no == nil || !f.no.MatchString(m) {
							why = f.Why
						}
					}
					if why != "" {
						break
					}
				}
				if why == "" {
					continue
				}
				excuse := ok.FindStringSubmatch(raw[i])
				if excuse == nil && i > 0 && strings.TrimSpace(code[i-1]) == "" { // 上一行只有注释
					excuse = ok.FindStringSubmatch(raw[i-1])
				}
				h := Hit{path, i + 1, r.Tag, why, shorten(raw[i], 120)}
				if excuse != nil {
					h.Why = strings.TrimSpace(excuse[1])
					waived = append(waived, h)
				} else {
					bad = append(bad, h)
				}
			}
		}
	}
	return
}

func report(hits []Hit) string {
	var b strings.Builder
	for i, h := range hits {
		if i == 30 {
			fmt.Fprintf(&b, "\n  ……共 %d 处", len(hits))
			break
		}
		fmt.Fprintf(&b, "\n  %s:%d  %s\n      %s", h.Path, h.Line, h.Why, h.Code)
	}
	return strings.TrimPrefix(b.String(), "\n")
}
