package store

import (
	"database/sql"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
)

type Project struct {
	ID       int64    `json:"-"`
	Code     string   `json:"code"`
	Name     string   `json:"name"`
	Root     string   `json:"root"`
	Rules    string   `json:"rules"`
	Shared   []string `json:"shared"`
	Archived bool     `json:"archived"`
}

// ProjectEdit 里没给的项保持不变。
type ProjectEdit struct {
	Name, Root, Rules *string
	Shared            *[]string
}

func (t *Tx) projects(where string, args ...any) []Project {
	return list(t, func(r *sql.Rows, p *Project) error {
		var shared string
		err := r.Scan(&p.ID, &p.Code, &p.Name, &p.Root, &p.Rules, &shared, &p.Archived)
		if err == nil {
			p.Shared = decode(shared)
		}
		return err
	}, "select id,code,name,root,rules,shared,archived is not null from project "+where, args...)
}

func (t *Tx) Projects() []Project { return t.projects("order by archived is not null,code") }

func (t *Tx) Project(code string) Project {
	found := t.projects("where code=?", strings.ToUpper(code))
	check(len(found) == 1, "没有 project %s", code)
	return found[0]
}

func (t *Tx) live(code string) Project {
	p := t.Project(code)
	check(!p.Archived, "%s 已归档", p.Code)
	return p
}

func folder(value string) string {
	value = native(strings.TrimSpace(value))
	check(filepath.IsAbs(value), "文件夹要写完整路径，例如 D:/shop 或 /Users/me/shop")
	path, err := filepath.EvalSymlinks(value)
	check(err == nil, "文件夹不存在 %s", value)
	info, err := os.Stat(path)
	check(err == nil && info.IsDir(), "不是文件夹 %s", value)
	return filepath.ToSlash(filepath.Clean(path))
}

var bashDrive = regexp.MustCompile(`^/([A-Za-z])(/|$)`)

// native 把 Windows 上 Git Bash 的 /c/shop 换成 C:/shop。
func native(path string) string {
	if runtime.GOOS == "windows" {
		return bashDrive.ReplaceAllString(path, "$1:/")
	}
	return path
}

func inside(child, parent string) bool {
	slash := func(s string) string { return strings.TrimRight(strings.ToLower(s), "/") + "/" }
	return strings.HasPrefix(slash(child), slash(parent))
}

func (t *Tx) checkRoot(root string, self int64) {
	for _, p := range t.projects("where root!='' and archived is null and id!=?", self) {
		check(!inside(root, p.Root) && !inside(p.Root, root),
			"文件夹与 %s 的 %s 重叠，同一个文件会归两个 project 管", p.Code, p.Root)
	}
}

var codeRule = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,11}$`)

func (t *Tx) AddProject(actor, code, name string) Project {
	code, name = strings.ToUpper(strings.TrimSpace(code)), strings.TrimSpace(name)
	check(codeRule.MatchString(code), "编号用 2 至 12 位英文字母或数字，以字母开头")
	check(name != "", "名称不能为空")
	check(one[int](t, "select count(*) from project where code=?", code) == 0, "编号 %s 已存在", code)
	t.exec("insert into project(code,name) values(?,?)", code, name)
	p := t.Project(code)
	t.record(p.ID, nil, actor, "project-add", map[string]any{"code": code, "name": name})
	return p
}

func (t *Tx) EditProject(actor, code string, e ProjectEdit) Project {
	p := t.live(code)
	before, after := map[string]any{}, map[string]any{}
	set := func(name string, old, new any) {
		before[name], after[name] = old, new
		value := new
		if v, ok := new.([]string); ok {
			value = encode(v)
		}
		t.exec("update project set "+name+"=? where id=?", value, p.ID)
	}
	if e.Name != nil {
		check(strings.TrimSpace(*e.Name) != "", "名称不能为空")
		set("name", p.Name, strings.TrimSpace(*e.Name))
	}
	if e.Root != nil {
		root := ""
		if strings.TrimSpace(*e.Root) != "" {
			root = folder(*e.Root)
			t.checkRoot(root, p.ID)
		}
		set("root", p.Root, root)
	}
	if e.Rules != nil {
		set("rules", p.Rules, strings.TrimSpace(*e.Rules))
	}
	if e.Shared != nil {
		shared := []string{}
		for _, v := range *e.Shared {
			if v = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(v), `\`, "/")); v != "" {
				shared = append(shared, v)
			}
		}
		slices.Sort(shared)
		set("shared", p.Shared, slices.Compact(shared))
	}
	check(len(after) > 0, "没有要改的内容")
	t.record(p.ID, nil, actor, "project-edit", map[string]any{"before": before, "after": after})
	return t.Project(code)
}

func (t *Tx) ArchiveProject(actor, code string) {
	p := t.live(code)
	busy := column[string](t, "select id from task where project=? and status in ('doing','review') order by number", p.ID)
	check(len(busy) == 0, "还有进行中或待验收的任务 %s", strings.Join(busy, "、"))
	t.exec("update project set archived=? where id=?", now(), p.ID)
	t.record(p.ID, nil, actor, "project-archive", nil)
}

func (t *Tx) RestoreProject(actor, code string) {
	p := t.Project(code)
	check(p.Archived, "%s 没有归档", p.Code)
	if p.Root != "" {
		t.checkRoot(p.Root, p.ID)
	}
	t.exec("update project set archived=null where id=?", p.ID)
	t.record(p.ID, nil, actor, "project-restore", nil)
}
