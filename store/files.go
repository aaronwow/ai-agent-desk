package store

import (
	"database/sql"
	"os"
	"regexp"
	"slices"
	"strings"
)

// item 是一项占用：文件、整个目录，或 类型:名称 形式的其他资源。
type item struct {
	path string
	wide bool
}

func (i item) String() string {
	if i.wide {
		return "!" + i.path
	}
	return i.path
}

type Held struct {
	Task   string `json:"task"`
	Title  string `json:"title"`
	Holder string `json:"holder"`
	Path   string `json:"path"`
	Wide   bool   `json:"wide"`
}

var (
	typed    = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]+:[^/]`)
	drive    = regexp.MustCompile(`^[A-Za-z]:/`)
	worktree = regexp.MustCompile(`^\.claude/worktrees/[^/]+/`)
)

func resource(p Project, value string) item {
	raw := strings.TrimSpace(value)
	wide := strings.HasPrefix(raw, "!")
	text := strings.ReplaceAll(strings.TrimSpace(strings.TrimLeft(raw, "!")), `\`, "/")
	check(text != "", "占用的内容不能为空")
	if typed.MatchString(text) {
		check(!wide, "只有目录能加 !")
		return item{strings.ToLower(text), false}
	}
	text = native(text)
	if drive.MatchString(text) || strings.HasPrefix(text, "/") {
		check(p.Root != "", "%s 还没设置文件夹，请写相对路径", p.Code)
		check(inside(text, p.Root), "路径不在 %s 的文件夹内 %s", p.Code, value)
		text = strings.TrimLeft(text[min(len(text), len(strings.TrimRight(p.Root, "/"))):], "/")
	}
	// Claude Code 的工作树是同一份代码的另一个副本，按原文件算。
	text = worktree.ReplaceAllString(text, "")
	slash := strings.HasSuffix(text, "/")
	parts := []string{}
	for _, part := range strings.Split(text, "/") {
		if part == "" || part == "." {
			continue
		}
		check(part != ".." && !strings.Contains(part, ":") && part == strings.TrimRight(part, ". "), "路径无效 %s", value)
		parts = append(parts, part)
	}
	check(len(parts) > 0, "不能占用整个 project")
	text = strings.Join(parts, "/")
	check(!strings.ContainsAny(text, "*?"), "写具体文件，不能用通配符 %s", value)
	if !wide {
		isDir := slash
		if p.Root != "" {
			info, err := os.Stat(p.Root + "/" + text)
			isDir = isDir || err == nil && info.IsDir()
		}
		check(!isDir, "%s 是目录。请列出实际要改的文件，确实要占整个目录就写成 !%s", text, text)
	}
	return item{strings.ToLower(text), wide}
}

func isShared(p Project, i item) bool {
	return !i.wide && slices.ContainsFunc(p.Shared, func(pattern string) bool {
		q := strings.NewReplacer(`\*`, ".*", `\?`, ".").Replace(regexp.QuoteMeta(pattern))
		return regexp.MustCompile("^" + q + "$").MatchString(i.path)
	})
}

// overlap 判断两项占用是否冲突。共用文件可以同时改，也可以位于别人占用的目录里。
func overlap(p Project, a, b item) bool {
	if isShared(p, a) || isShared(p, b) {
		return false
	}
	return a.path == b.path || a.wide && strings.HasPrefix(b.path, a.path+"/") || b.wide && strings.HasPrefix(a.path, b.path+"/")
}

// Holdings 列出一个 project 里正在占用的内容。
func (t *Tx) Holdings(p Project) []Held {
	return list(t, func(r *sql.Rows, h *Held) error { return r.Scan(&h.Task, &h.Title, &h.Holder, &h.Path, &h.Wide) },
		"select h.task,t.title,t.holder,h.path,h.wide from held h join task t on t.id=h.task where h.project=? order by h.task,h.path", p.ID)
}

// Conflicts 返回别的任务已经占用、与 files 冲突的内容。
func (t *Tx) Conflicts(p Project, files []string, self string) []Held {
	wanted := []item{}
	for _, f := range files {
		wanted = append(wanted, resource(p, f))
	}
	return slices.DeleteFunc(t.Holdings(p), func(h Held) bool {
		return h.Task == self || !slices.ContainsFunc(wanted, func(w item) bool { return overlap(p, w, item{h.Path, h.Wide}) })
	})
}

func (t *Tx) occupy(p Project, task string, files []string) []string {
	hit := []string{}
	for _, h := range t.Conflicts(p, files, task) {
		hit = append(hit, item{h.Path, h.Wide}.String()+" 在 "+h.Task+"（"+h.Holder+"）手上")
	}
	check(len(hit) == 0, "文件被占用：%s", strings.Join(hit, "；"))
	out := []string{}
	for _, f := range files {
		i := resource(p, f)
		t.exec("insert into held values(?,?,?,?) on conflict(task,path) do update set wide=max(wide,excluded.wide)",
			task, p.ID, i.path, i.wide)
		out = append(out, i.String())
	}
	return out
}

func (t *Tx) free(task string) { t.exec("delete from held where task=?", task) }
