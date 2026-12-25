package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
)

// 领取时记下工作区的样子，交付时算出之后真正变过的文件。

const emptyTree = "4b825dc642cb6eb9a060e54bf8d69288fbee4904" // git 的空目录树，仓库还没有提交时用

type Snapshot struct {
	Head  string              `json:"head"`
	Dirty map[string][2]int64 `json:"dirty"` // 路径 -> 修改时间和大小，文件不存在时是 0,0
}

func (d *Desk) git(args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", d.root}, args...)...)
	var out, bad bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &bad
	if err := cmd.Run(); err != nil {
		return "", errNoGit
	}
	return out.String(), nil
}

func (d *Desk) stamp(path string) [2]int64 {
	s, err := os.Stat(filepath.Join(d.root, path))
	if err != nil {
		return [2]int64{}
	}
	return [2]int64{s.ModTime().UnixNano(), s.Size()}
}

// inside 去掉仓库里项目文件夹之前的部分，不算 .desk 自己的文件。
func inside(name, prefix string) (string, bool) {
	name, ok := strings.CutPrefix(name, prefix)
	return name, ok && name != "" && !strings.HasPrefix(name, ".desk/")
}

func (d *Desk) prefix() (string, bool) {
	p, err := d.git("rev-parse", "--show-prefix")
	return strings.TrimSpace(p), err == nil
}

func (d *Desk) snapshot() *Snapshot {
	prefix, ok := d.prefix()
	if !ok {
		return nil
	}
	head, _ := d.git("rev-parse", "-q", "--verify", "HEAD")
	s := &Snapshot{Head: strings.TrimSpace(head), Dirty: map[string][2]int64{}}
	out, err := d.git("status", "--porcelain=v1", "-z", "-uall", "--", ".")
	if err != nil {
		halt("git status 失败，先解决 git 的问题")
	}
	parts := strings.Split(out, "\x00")
	for i := 0; i < len(parts); i++ {
		if len(parts[i]) < 4 {
			continue
		}
		names := []string{parts[i][3:]}
		if c := parts[i][0]; (c == 'R' || c == 'C') && i+1 < len(parts) {
			i++
			names = append(names, parts[i])
		}
		for _, n := range names {
			if p, ok := inside(n, prefix); ok {
				s.Dirty[p] = d.stamp(p)
			}
		}
	}
	return s
}

// since 返回领取之后变过的文件。没有 git 基线时第二个值是 false。
func (d *Desk) since(base string) ([]string, bool) {
	var old Snapshot
	if base == "" || json.Unmarshal([]byte(base), &old) != nil {
		return nil, false
	}
	cur := d.snapshot()
	if cur == nil {
		return nil, false
	}
	names := map[string]bool{}
	for n := range old.Dirty {
		names[n] = true
	}
	for n := range cur.Dirty {
		names[n] = true
	}
	if old.Head != cur.Head {
		from := old.Head
		if from == "" {
			from = emptyTree
		}
		prefix, _ := d.prefix()
		out, err := d.git("diff", "--name-only", "--no-renames", "-z", from, cur.Head, "--", ".")
		if err != nil {
			halt("领取时的提交找不到了，请负责人核对这项任务改过的文件")
		}
		for _, n := range strings.Split(out, "\x00") {
			if p, ok := inside(n, prefix); ok {
				names[p] = true
			}
		}
	}
	var changed []string
	for _, n := range sortedKeys(names) {
		if was, ok := old.Dirty[n]; ok && was == d.stamp(n) {
			continue // 领取前就是这样，只是中途被提交或原样留着
		}
		changed = append(changed, n)
	}
	return changed, true
}

func clean(p string) string {
	p = strings.TrimSuffix(strings.TrimPrefix(strings.ReplaceAll(p, "\\", "/"), "./"), "/")
	if runtime.GOOS == "windows" {
		p = strings.ToLower(p)
	}
	return p
}

var globs sync.Map

func glob(pattern, path string) bool {
	v, ok := globs.Load(pattern)
	if !ok {
		q := regexp.QuoteMeta(pattern)
		q = strings.ReplaceAll(strings.ReplaceAll(q, `\*`, `.*`), `\?`, `.`)
		v, _ = globs.LoadOrStore(pattern, regexp.MustCompile("^"+q+"$"))
	}
	return v.(*regexp.Regexp).MatchString(path)
}

// match 判断路径是否落在范围里。范围可以是文件、文件夹或带 * 的写法。
func match(path string, patterns []string) bool {
	path = clean(path)
	for _, p := range patterns {
		if p = clean(p); p == NONE {
			continue
		}
		if p == "" || p == "." || path == p || strings.HasPrefix(path, p+"/") {
			return true
		}
		if strings.ContainsAny(p, "*?") && (glob(p, path) || glob(strings.ReplaceAll(p, "**/", ""), path)) {
			return true
		}
	}
	return false
}

// overlap 判断两个范围会不会碰到同一个文件。带 * 的按它前面的固定部分算，宁可多拦。
func overlap(a, b string) bool {
	fixed := func(p string) string {
		if i := strings.IndexAny(p, "*?"); i >= 0 {
			p = p[:strings.LastIndex(p[:i], "/")+1]
		}
		return strings.TrimSuffix(p, "/")
	}
	a, b = clean(a), clean(b)
	if a == NONE || b == NONE {
		return false
	}
	if !strings.ContainsAny(a, "*?") && strings.ContainsAny(b, "*?") {
		a, b = b, a
	}
	if strings.ContainsAny(a, "*?") && !strings.ContainsAny(b, "*?") && filepath.Ext(b) != "" {
		return match(b, []string{a})
	}
	a, b = fixed(a), fixed(b)
	return a == "" || b == "" || a == "." || b == "." || a == b || strings.HasPrefix(a, b+"/") || strings.HasPrefix(b, a+"/")
}

func (d *Desk) tracked() []string {
	var out []string
	if list, err := d.git("ls-files", "-z", "-co", "--exclude-standard"); err == nil {
		seen := map[string]bool{}
		for _, p := range strings.Split(list, "\x00") {
			if p != "" && !seen[p] && !strings.HasPrefix(p, ".desk/") {
				seen[p] = true
				out = append(out, p)
			}
		}
	} else {
		skip := map[string]bool{".git": true, ".desk": true, "node_modules": true, "target": true, "Intermediate": true, "Saved": true, "Binaries": true, "DerivedDataCache": true}
		filepath.WalkDir(d.root, func(p string, e fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if e.IsDir() && skip[e.Name()] {
				return filepath.SkipDir
			}
			if !e.IsDir() {
				rel, _ := filepath.Rel(d.root, p)
				out = append(out, filepath.ToSlash(rel))
			}
			return nil
		})
	}
	sort.Strings(out)
	return out
}
