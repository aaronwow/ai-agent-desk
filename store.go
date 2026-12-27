package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// stop 是规则不允许或参数不对，原样告诉使用者。深处用 halt 抛出，只在命令和网页的入口接住。
type stop string

func halt(format string, a ...any) { panic(stop(fmt.Sprintf(format, a...))) }

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func now() float64 { return float64(time.Now().UnixNano()) / 1e9 }

type Check struct {
	Name    string   `json:"name"`
	When    []string `json:"when"`
	Cmd     string   `json:"cmd"`
	Minutes int      `json:"minutes,omitempty"`
}

// Attached 记下接入时动过的文件，移除时照着恢复。
type Attached struct {
	Created bool   `json:"created"`
	Gap     string `json:"gap"`
}

type Config struct {
	Port       int                 `json:"port"`
	MaxRunning int                 `json:"max_running"` // 同时最多几项在做，0 表示不限
	HeavySlots int                 `json:"heavy_slots"` // 编译这类重操作同时最多跑几个
	Heavy      []string            `json:"heavy"`       // 除 skill 标出的以外，还有哪些操作算重操作
	HeavyOrder [][]string          `json:"heavy_order"` // 重操作谁先，一行一档，写岗位编号。同一档先到先做
	RetroEvery int                 `json:"retro_every"` // 每验收几项提醒复盘，拖到两倍就不能派新活，0 表示不管
	NotesLines int                 `json:"notes_lines"` // 一份 notes 最多几行，超过两倍就不能派新活，0 表示不管
	Shared     []string            `json:"shared"`      // 大家都会改几行的文件，不算占用
	Limits     map[string]float64  `json:"limits"`      // 操作的耗时上限，单位秒
	Checks     []Check             `json:"checks"`      // 交付时自动跑
	Attached   map[string]Attached `json:"attached"`
}

type Role struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Dept   string `json:"dept"`
	Doc    string `json:"-"`
	Review bool   `json:"review"`
}

type Dept struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Doc   string `json:"doc,omitempty"`
}

type Operation struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Heavy bool   `json:"heavy"`
}

// Skill 是放在 .desk/skills 里的一个文件夹。SKILL.md 必有，skill.json 可以没有。
type Skill struct {
	Name, About, Dir string
	Departments      []Dept      `json:"departments"`
	Operations       []Operation `json:"operations"`
	Layers           []string    `json:"layers"`
	Plan             string      `json:"plan"`
}

type Desk struct {
	home, root string // .desk 的位置和干活的文件夹。在 git worktree 里两者不在一处
	who, role  string // eng-ui/2 的岗位是 eng-ui
	db         *sql.DB
	tx         *sql.Tx
	conf       Config
	roles      map[string]Role
	order      []string
	skills     []Skill
}

// steps 是数据结构的每一版，只往后加，不改已有的。
var steps = []string{schema, `
alter table fact add column roles text not null default '[]';
alter table fact add column files text not null default '[]';
alter table fact add column general integer not null default 0;
create table seen(who text primary key, num integer not null, books text not null default '{}');
`, `
alter table task add column gate text not null default '';
create table gate(name text primary key, opened integer not null, who text not null, why text not null, at real not null);
`}

const schema = `
create table task(
  num integer primary key autoincrement, title text not null, goal text not null default '', accept text not null default '',
  role text not null, layer integer not null default 5, prio integer not null default 2, pinned real not null default 0,
  status text not null check(status in('proposed','todo','running','review','done','blocked','paused','closed')),
  holder text not null default '', place text not null default '', scope text not null default '[]', files text not null default '[]', base text not null default '',
  result text not null default '', reason text not null default '', merged integer references task(num),
  created real not null, updated real not null, started real, finished real, spent real not null default 0);
create table need(task integer not null references task(num), onto integer not null references task(num), primary key(task,onto), check(task<>onto));
create table note(num integer primary key autoincrement, task integer not null references task(num), at real not null, who text not null, kind text not null, body text not null);
create table ask(num integer primary key autoincrement, task integer references task(num), at real not null, who text not null,
  target text not null check(target in('lead','user')), question text not null, why text not null default '', options text not null default '[]',
  answer text not null default '', by text not null default '', answered real);
create table fact(num integer primary key autoincrement, key text not null, title text not null, body text not null, bounds text not null default '',
  evidence text not null default '', level text not null check(level in('confirmed','lead','withdrawn')), who text not null, task integer, at real not null);
create table run(num integer primary key autoincrement, at real not null, who text not null, task integer references task(num), op text not null,
  cmd text not null default '', seconds real not null, waited real not null default 0, ok integer not null, remark text not null default '');
create table improve(num integer primary key autoincrement, at real not null, who text not null, kind text not null check(kind in('flow','tool','prompt')),
  title text not null, op text not null default '', status text not null check(status in('proposed','trying','kept','dropped')),
  before real, started real, after real, ended real, result text not null default '');
create table event(num integer primary key autoincrement, at real not null, who text not null, action text not null, task integer, detail text not null);
create trigger event_no_update before update on event begin select raise(abort,'日志只增不改'); end;
create trigger event_no_delete before delete on event begin select raise(abort,'日志只增不改'); end;
create index note_task on note(task);
create index event_task on event(task);
create index run_op on run(op);
`

func exists(path string) bool { _, err := os.Stat(path); return err == nil }

func installed(home string) bool {
	return exists(filepath.Join(home, "START.md")) && exists(filepath.Join(home, "config.json"))
}

// locate 从当前文件夹往上找 .desk。在 git worktree 里用主项目那一份，各处看到同一批任务。
func locate() (home, root string) {
	cwd, err := os.Getwd()
	must(err)
	if filepath.Base(cwd) == ".desk" {
		cwd = filepath.Dir(cwd)
	}
	for dir := cwd; ; dir = filepath.Dir(dir) {
		if text, err := os.ReadFile(filepath.Join(dir, ".git")); err == nil {
			git := filepath.ToSlash(strings.TrimSpace(strings.TrimPrefix(string(text), "gitdir:")))
			if main, _, ok := strings.Cut(git, "/.git/worktrees/"); ok {
				for d := cwd; ; d = filepath.Dir(d) {
					rel, _ := filepath.Rel(dir, d)
					if h := filepath.Join(filepath.FromSlash(main), rel, ".desk"); installed(h) {
						return h, d
					}
					if d == dir {
						break
					}
				}
			}
		}
		if h := filepath.Join(dir, ".desk"); installed(h) {
			return h, dir
		}
		if filepath.Dir(dir) == dir {
			return "", cwd
		}
	}
}

func readConfig(home string) Config {
	c := Config{Port: 8766, HeavySlots: 1, RetroEvery: 10, NotesLines: 60, HeavyOrder: [][]string{}, Heavy: []string{}, Shared: []string{}, Limits: map[string]float64{}, Checks: []Check{}, Attached: map[string]Attached{}}
	if data, err := os.ReadFile(filepath.Join(home, "config.json")); err == nil {
		if err := json.Unmarshal(trimBOM(data), &c); err != nil {
			halt("config.json 写错了：%v", err)
		}
	}
	return c
}

func (c Config) save(home string) {
	must(os.WriteFile(filepath.Join(home, "config.json"), append(pretty(c), '\n'), 0o644))
}

func pretty(v any) []byte {
	var b strings.Builder
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	e.SetIndent("", "  ")
	must(e.Encode(v))
	return []byte(strings.TrimSpace(b.String()))
}

func compact(v any) string {
	var b strings.Builder
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	must(e.Encode(v))
	return strings.TrimSpace(b.String())
}

func trimBOM(b []byte) []byte { return []byte(strings.TrimPrefix(string(b), "\ufeff")) }

func open(who string) *Desk {
	home, root := locate()
	if home == "" {
		halt("这个文件夹还没装任务系统。在项目文件夹里运行 desk init")
	}
	d := &Desk{home: home, root: root, conf: readConfig(home), roles: map[string]Role{}}
	d.loadSkills()
	d.who = who
	d.role, _, _ = strings.Cut(who, "/")
	if _, ok := d.roles[d.role]; !ok && who != "" && who != "user" {
		halt("没有 %s 这个岗位。运行 %s roles 看全部岗位", d.role, RUN)
	}
	must(os.MkdirAll(filepath.Join(home, "data"), 0o755))
	db, err := openDB(filepath.Join(home, "data", "desk.sqlite3"))
	must(err)
	d.db = db
	if d.version() > len(steps) {
		halt("任务数据是更新的程序建的，这个 desk 太旧。用新版 desk 再运行一次 init")
	}
	if d.version() < len(steps) {
		d.write(func() {
			for v := d.version(); v < len(steps); v++ {
				d.exec(steps[v])
				d.exec(fmt.Sprintf("pragma user_version=%d", v+1))
			}
		})
	}
	return d
}

func openDB(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", path+"?_txlock=immediate&_pragma=busy_timeout(15000)&_pragma=foreign_keys(1)")
	if err == nil {
		db.SetMaxOpenConns(1)
	}
	return db, err
}

func (d *Desk) version() int { return int(d.rows("pragma user_version")[0].num("user_version")) }

// front 读手册开头 --- 之间的 key: value。
func front(path string) map[string]string {
	data, err := os.ReadFile(path)
	must(err)
	out, parts := map[string]string{}, strings.SplitN(string(trimBOM(data)), "---", 3)
	if len(parts) < 3 || strings.TrimSpace(parts[0]) != "" {
		return out
	}
	for _, line := range strings.Split(parts[1], "\n") {
		if k, v, ok := strings.Cut(line, ":"); ok {
			out[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"`)
		}
	}
	return out
}

func readSkill(dir string) (Skill, bool) {
	s := Skill{Dir: dir}
	doc := filepath.Join(dir, "SKILL.md")
	if !exists(doc) {
		return s, false
	}
	head := front(doc)
	s.Name, s.About = head["name"], head["description"]
	if s.Name == "" {
		s.Name = filepath.Base(dir)
	}
	if data, err := os.ReadFile(filepath.Join(dir, "skill.json")); err == nil {
		if err := json.Unmarshal(trimBOM(data), &s); err != nil {
			halt("%s 里的 skill.json 写错了：%v", dir, err)
		}
	}
	return s, true
}

func (d *Desk) loadSkills() {
	add := func(r Role) {
		if _, ok := d.roles[r.ID]; !ok {
			d.order = append(d.order, r.ID)
		}
		d.roles[r.ID] = r
	}
	prompt := func(name string) string { return filepath.Join(d.home, "prompts", name) }
	add(Role{ID: "lead", Name: "负责人", Doc: prompt("lead.md"), Review: true})
	add(Role{ID: "worker", Name: "执行者"})
	add(Role{ID: "reviewer", Name: "验收者", Doc: prompt("review.md"), Review: true})
	folders := []string{filepath.Join(d.home, "roles")}
	list, _ := filepath.Glob(filepath.Join(d.home, "skills", "*"))
	for _, dir := range list {
		if s, ok := readSkill(dir); ok {
			d.skills = append(d.skills, s)
			folders = append(folders, filepath.Join(dir, "roles"))
		}
	}
	for _, dir := range folders {
		files, _ := filepath.Glob(filepath.Join(dir, "*.md"))
		for _, f := range files {
			id := strings.TrimSuffix(filepath.Base(f), ".md")
			if strings.HasPrefix(id, "_") {
				continue
			}
			head := front(f)
			if head["id"] != id || head["name"] == "" {
				halt("%s 开头要写 id 和 name，id 与文件名相同", f)
			}
			add(Role{ID: id, Name: head["name"], Dept: head["dept"], Doc: f, Review: head["review"] == "yes"})
		}
	}
}

func (d *Desk) departments() (out []Dept) {
	for _, s := range d.skills {
		for _, x := range s.Departments {
			if x.Doc != "" {
				x.Doc = filepath.Join(s.Dir, x.Doc)
			}
			out = append(out, x)
		}
	}
	return
}

func (d *Desk) operations() map[string]Operation {
	out := map[string]Operation{}
	for _, s := range d.skills {
		for _, o := range s.Operations {
			out[o.ID] = o
		}
	}
	for _, id := range d.conf.Heavy {
		o := out[id]
		o.ID, o.Heavy = id, true
		if o.Title == "" {
			o.Title = id
		}
		out[id] = o
	}
	return out
}

func (d *Desk) layers() []string {
	for _, s := range d.skills {
		if len(s.Layers) > 0 {
			return s.Layers
		}
	}
	return []string{}
}

// rel 把 .desk 里的路径写成从项目根看的样子。
func (d *Desk) rel(path string) string {
	r, err := filepath.Rel(filepath.Dir(d.home), path)
	must(err)
	return filepath.ToSlash(r)
}

// Row 是查询结果的一行，直接转成 JSON 给网页用。
type Row map[string]any

func (r Row) str(k string) string { s, _ := r[k].(string); return s }
func (r Row) num(k string) float64 {
	switch v := r[k].(type) {
	case int64:
		return float64(v)
	case float64:
		return v
	}
	return 0
}
func (r Row) int(k string) int { return int(r.num(k)) }

func (d *Desk) rows(query string, args ...any) []Row {
	run := d.db.Query
	if d.tx != nil {
		run = d.tx.Query
	}
	rs, err := run(query, args...)
	must(err)
	defer rs.Close()
	cols, err := rs.Columns()
	must(err)
	out := []Row{}
	for rs.Next() {
		vals, refs := make([]any, len(cols)), make([]any, len(cols))
		for i := range vals {
			refs[i] = &vals[i]
		}
		must(rs.Scan(refs...))
		row := Row{}
		for i, c := range cols {
			row[c] = vals[i]
		}
		out = append(out, row)
	}
	must(rs.Err())
	return out
}

// exec 只在 write 里用，返回新行的编号。
func (d *Desk) exec(query string, args ...any) int {
	r, err := d.tx.Exec(query, args...)
	must(err)
	id, _ := r.LastInsertId()
	return int(id)
}

// write 先取得写入锁再检查，检查、修改和日志一起成功或一起撤回。
func (d *Desk) write(work func()) {
	tx, err := d.db.Begin()
	must(err)
	d.tx = tx
	defer func() {
		d.tx = nil
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		}
		must(tx.Commit())
	}()
	work()
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func copyTree(from, to string) {
	must(filepath.WalkDir(from, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		if e.IsDir() {
			return os.MkdirAll(filepath.Join(to, rel), 0o755)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(to, rel), data, 0o644)
	}))
}

var errNoGit = errors.New("不在 git 里")
