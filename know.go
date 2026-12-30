package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// 岗位经验：谁都能记，记下马上生效，按岗位和文件送到用得上的人面前。
// 规矩写在手册和 notes 里，由负责人改。

const showFacts = 40 // 开工时最多列几条

// LIBRARY 写给资料库的经验：开工和更新时不列，领任务碰到相关文件或用 recall 查才出现。
const LIBRARY = "library"

type Fact struct {
	Num, Task                                      int
	Key, Title, Body, Bounds, Evidence, Level, Who string
	At                                             float64
	Roles, Files                                   []string
	General                                        bool
	Stale, Pending                                 int // 之后改过相关文件的任务，所属但还没验收的任务
}

func (f Fact) row() Row {
	return Row{"num": f.Num, "key": f.Key, "title": f.Title, "body": f.Body, "bounds": f.Bounds, "evidence": f.Evidence, "level": f.Level, "who": f.Who, "task": f.Task, "at": f.At,
		"roles": f.Roles, "files": f.Files, "general": f.General, "stale": f.Stale, "pending": f.Pending}
}

// facts 每个关键词只取最新一条，新的在前。
func (d *Desk) facts(withdrawn bool) []Fact {
	out, tasks := []Fact{}, d.tasks()
	state := map[int]Task{}
	touched := changes{}
	for i, t := range tasks {
		state[t.Num] = t
		if t.Status == "review" || t.Status == "done" {
			touched.add(i, t.result().Files)
		}
	}
	for _, r := range d.rows("select * from fact where num in(select max(num) from fact group by key) order by num desc") {
		f := Fact{Num: r.int("num"), Task: r.int("task"), Key: r.str("key"), Title: r.str("title"), Body: r.str("body"), Bounds: r.str("bounds"),
			Evidence: r.str("evidence"), Level: r.str("level"), Who: r.str("who"), At: r.num("at"), General: r.int("general") == 1}
		must(json.Unmarshal([]byte(r.str("roles")), &f.Roles))
		must(json.Unmarshal([]byte(r.str("files")), &f.Files))
		if f.Level == "withdrawn" && !withdrawn {
			continue
		}
		if t, ok := state[f.Task]; ok && t.Status != "done" {
			f.Pending = f.Task
		}
		if i := touched.last(f.Files, func(i int) bool { return tasks[i].Num != f.Task && tasks[i].Finished > f.At }); i >= 0 {
			f.Stale = tasks[i].Num
		}
		out = append(out, f)
	}
	return out
}

// changes 按路径和它的每一层上级文件夹记下改过它的任务（任务在列表里的位置）。
// 经验有上千条、任务有几百项，逐对比较路径会让看板和命令慢到几秒。
type changes struct {
	under map[string][]int
	files map[string][]int
}

func (c *changes) add(i int, paths []string) {
	if c.under == nil {
		c.under, c.files = map[string][]int{}, map[string][]int{}
	}
	for _, p := range paths {
		p = clean(p)
		c.files[p] = append(c.files[p], i)
		for {
			c.under[p] = append(c.under[p], i)
			cut := strings.LastIndexByte(p, '/')
			if cut < 0 {
				break
			}
			p = p[:cut]
		}
	}
}

// last 在改过这些范围的任务里找位置最靠后且 ok 的一个，没有是 -1。范围的写法同 match。
func (c changes) last(patterns []string, ok func(int) bool) int {
	best := -1
	take := func(list []int) {
		for _, i := range list {
			if i > best && ok(i) {
				best = i
			}
		}
	}
	for _, p := range patterns {
		switch p = clean(p); {
		case p == NONE:
		case p == "" || p == ".":
			for _, list := range c.files {
				take(list)
			}
		default:
			take(c.under[p])
			if strings.ContainsAny(p, "*?") {
				for path, list := range c.files {
					if match(path, []string{p}) {
						take(list)
					}
				}
			}
		}
	}
	return best
}

// fact 按 K12 或关键词找。K12 后来更新过，就给最新的那条。
func (d *Desk) fact(name string) (Fact, bool) {
	key := strings.ToLower(strings.Trim(strings.TrimSpace(name), "/"))
	if n, ok := strings.CutPrefix(key, "k"); ok && n != "" && strings.Trim(n, "0123456789") == "" {
		if r := d.rows("select key from fact where num=?", number(key, "K")); len(r) > 0 {
			key = r[0].str("key")
		}
	}
	for _, f := range d.facts(true) {
		if f.Key == key {
			return f, true
		}
	}
	return Fact{}, false
}

// serves 这条经验是不是写给这个岗位的。可以写岗位、部门或 all。
func (d *Desk) serves(f Fact, role string) bool {
	dept := d.roles[role].Dept
	return len(f.Roles) == 0 || slices.Contains(f.Roles, "all") || slices.Contains(f.Roles, role) || dept != "" && slices.Contains(f.Roles, dept)
}

func (d *Desk) knows(role string) (out []Fact) {
	for _, f := range d.facts(false) {
		if d.serves(f, role) {
			out = append(out, f)
		}
	}
	return
}

// near 和一项任务有关的经验：说的是它要改的文件，或来自它的前置任务。
func (d *Desk) near(t Task) (out []Fact) {
	from := []int{}
	for _, n := range d.needs(t.Num) {
		from = append(from, n.Num)
	}
	for _, f := range d.facts(false) {
		if f.Task == t.Num && t.Num > 0 {
			continue
		}
		hit := slices.Contains(from, f.Task)
		for _, a := range f.Files {
			hit = hit || slices.ContainsFunc(t.Scope, func(b string) bool { return overlap(a, b) })
		}
		if hit {
			out = append(out, f)
		}
	}
	return
}

// touchedBy 是这次改动碰到的、说的是同一些文件的旧经验。
func (d *Desk) touchedBy(num int, files []string) (out []Fact) {
	for _, f := range d.facts(false) {
		if f.Task != num && slices.ContainsFunc(files, func(p string) bool { return match(p, f.Files) }) {
			out = append(out, f)
		}
	}
	return
}

func (f Fact) marks() string {
	out := ""
	if f.Level == "lead" {
		out += "（待核）"
	}
	if f.Pending > 0 {
		out += fmt.Sprintf("（T%d 还没验收）", f.Pending)
	}
	if f.Stale > 0 {
		out += fmt.Sprintf("（T%d 改过相关文件，用前先核对）", f.Stale)
	}
	return out
}

func (f Fact) line() string {
	return fmt.Sprintf("  K%d %s%s：%s", f.Num, f.Title, f.marks(), shorten(strings.ReplaceAll(f.Body, "\n", " "), 160))
}

func (f Fact) full() string {
	out := fmt.Sprintf("K%d %s  %s%s\n    %s", f.Num, f.Key, f.Title, f.marks(), strings.ReplaceAll(f.Body, "\n", "\n    "))
	for _, x := range [][2]string{{"适用范围", f.Bounds}, {"依据", f.Evidence}, {"写给", strings.Join(f.Roles, "、")}, {"相关文件", strings.Join(f.Files, "、")}} {
		if x[1] != "" {
			out += "\n    " + x[0] + "：" + x[1]
		}
	}
	return out
}

func factLines(list []Fact, limit int) (out []string) {
	for _, f := range list[:min(len(list), limit)] {
		out = append(out, f.line())
	}
	if len(list) > limit {
		out = append(out, fmt.Sprintf("  还有 %d 条，用 %s recall 关键词 查", len(list)-limit, RUN))
	}
	return
}

type Lesson struct {
	Key      string   `json:"key"`
	Title    string   `json:"title"`
	Body     string   `json:"body"`
	Bounds   string   `json:"bounds"`
	Evidence string   `json:"evidence"`
	Level    string   `json:"level"`
	Task     string   `json:"task"`
	Roles    []string `json:"for"`
	Files    []string `json:"files"`
	General  bool     `json:"general"`
	Update   bool     `json:"update"`
}

// learnAll 一次记一批，有一条不合格就全部不记。
func (d *Desk) learnAll(list []Lesson) int {
	d.named()
	d.write(func() {
		have, seen := map[string]bool{}, map[string]bool{}
		for _, f := range d.facts(false) {
			have[f.Key] = true
		}
		for i, l := range list {
			l = d.checkLesson(l)
			if have[l.Key] || seen[l.Key] {
				halt("第 %d 条的关键词 %s 已经有了，换一个，或单独用 --update 更新", i+1, l.Key)
			}
			seen[l.Key] = true
			d.record(d.lessonFact(l))
		}
	})
	return len(list)
}

// checkLesson 查一条写得对不对，不碰数据。
func (d *Desk) checkLesson(l Lesson) Lesson {
	l.Key = strings.ToLower(strings.Trim(need(l.Key, "关键词", 2), "/"))
	l.Title, l.Body = need(l.Title, "标题", 2), need(l.Body, "内容", 2)
	if l.Level == "" {
		l.Level = "confirmed"
	}
	if l.Level != "confirmed" && l.Level != "lead" {
		halt("--level 是 confirmed（已核实）或 lead（线索）。作废用 recheck --drop")
	}
	if l.Level == "confirmed" && strings.TrimSpace(l.Evidence) == "" {
		halt("已核实的经验要写 --evidence。还没核实就用 --level lead")
	}
	for _, r := range l.Roles {
		_, ok := d.roles[r]
		if !ok && r != "all" && r != LIBRARY && !slices.ContainsFunc(d.departments(), func(x Dept) bool { return x.ID == r }) {
			halt("--for 写岗位编号、部门编号、all 或 library，没有 %s", r)
		}
	}
	return l
}

func (d *Desk) lessonFact(l Lesson) Fact {
	if len(l.Roles) == 0 {
		l.Roles = []string{d.role}
		if d.role == "lead" || d.role == "reviewer" {
			l.Roles = []string{"all"}
		}
	}
	if r := d.role; r != "lead" && r != "reviewer" && !slices.Contains(l.Roles, LIBRARY) && !d.serves(Fact{Roles: l.Roles}, r) {
		l.Roles = append(slices.Clone(l.Roles), r) // 接手自己岗位的新对话也要看到
	}
	task := d.current()
	if l.Task != "" {
		task = d.task(l.Task).Num
	}
	return Fact{Key: l.Key, Title: l.Title, Body: l.Body, Bounds: l.Bounds, Evidence: l.Evidence, Level: l.Level, Task: task, Roles: l.Roles, Files: l.Files, General: l.General}
}

func (d *Desk) learn(l Lesson) (num int) {
	d.named()
	l = d.checkLesson(l)
	d.write(func() {
		if old, ok := d.fact(l.Key); ok && old.Key == l.Key && old.Level != "withdrawn" {
			if !l.Update {
				halt("%s 已经有一条：\n%s\n说的是同一件事就加 --update 更新它，不是就换个关键词", l.Key, old.full())
			}
			if len(l.Roles) == 0 {
				l.Roles = old.Roles
			}
			if len(l.Files) == 0 {
				l.Files = old.Files
			}
			l.Bounds, l.General = or(l.Bounds, old.Bounds), l.General || old.General
		} else if l.Update {
			halt("还没有 %s 这一条，去掉 --update", l.Key)
		}
		num = d.record(d.lessonFact(l))
	})
	return
}

func (d *Desk) record(f Fact) int {
	var task any
	if f.Task > 0 {
		task = f.Task
	}
	n := d.exec("insert into fact(key,title,body,bounds,evidence,level,who,task,at,roles,files,general) values(?,?,?,?,?,?,?,?,?,?,?,?)",
		f.Key, f.Title, f.Body, f.Bounds, f.Evidence, f.Level, d.who, task, now(), compact(append([]string{}, f.Roles...)), compact(append([]string{}, f.Files...)), f.General)
	d.log("learn", 0, map[string]any{"key": f.Key, "level": f.Level})
	return n
}

// recheck 重新核对一条：还成立就更新依据和时间，不成立就作废。旧的那条留着可查。
func (d *Desk) recheck(name, how string, drop bool) (f Fact) {
	d.named()
	how = need(how, "怎么核对的、结果如何", 4)
	d.write(func() {
		old, ok := d.fact(name)
		if !ok || old.Level == "withdrawn" {
			halt("没有 %s 这条经验", name)
		}
		f = old
		f.Evidence, f.Level, f.Task, f.Stale, f.Pending = how, "confirmed", d.current(), 0, 0
		if drop {
			f.Level = "withdrawn"
		}
		f.Num = d.record(f)
	})
	return
}

func (d *Desk) recall(query string) (out []Fact) {
	if f, ok := d.fact(query); ok && f.Level != "withdrawn" {
		return []Fact{f}
	}
	for _, f := range d.facts(false) {
		text, hit := strings.ToLower(strings.Join(append(append([]string{f.Key, f.Title, f.Body, f.Bounds}, f.Files...), f.Roles...), " ")), true
		for _, w := range strings.Fields(strings.ToLower(query)) {
			hit = hit && strings.Contains(text, w)
		}
		if hit {
			out = append(out, f)
		}
	}
	return
}

// learned 核对交付时写的经验编号。
func (d *Desk) learned(text string) (out []string) {
	text = need(text, "这次学到什么，先用 learn 记下再写编号，例如 K3 K5。没有就写“无”", 1)
	if text == NONE {
		return
	}
	for _, k := range strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune(" ,，、", r) }) {
		f, ok := d.fact(k)
		if !ok {
			halt("没有 %s 这条经验。先用 learn 记下，再写编号，例如 --learned \"K3 K5\"。没有就写“无”", k)
		}
		out = append(out, fmt.Sprintf("K%d", f.Num))
	}
	return
}

// ---- 有更新就告诉还开着的对话 ----

func (d *Desk) bookSums() map[string]string {
	out := map[string]string{}
	for _, p := range append([]string{filepath.Join(d.home, "START.md")}, d.bookPaths(d.role)...) {
		data, _ := os.ReadFile(p)
		out[d.rel(p)] = fmt.Sprintf("%x", sha256.Sum256(data))[:16]
	}
	return out
}

// seen 记下这个对话看到哪了。
func (d *Desk) seen(num int, books map[string]string) {
	d.write(func() {
		d.exec("insert into seen(who,num,books) values(?,?,?) on conflict(who) do update set num=excluded.num,books=excluded.books", d.who, num, compact(books))
	})
}

func (d *Desk) lastFact() int { return d.rows("select coalesce(max(num),0) n from fact")[0].int("n") }

// news 是上次看过以后别人新记、更新或作废的经验，和改过的手册。每条只提醒一次。
func (d *Desk) news() string {
	if d.who == "" || d.who == "user" {
		return ""
	}
	r := d.rows("select num,books from seen where who=?", d.who)
	if len(r) == 0 {
		return ""
	}
	out, last, books, before := []string{}, d.lastFact(), d.bookSums(), map[string]string{}
	must(json.Unmarshal([]byte(r[0].str("books")), &before))
	for _, p := range sortedKeys(books) {
		if before[p] != books[p] {
			out = append(out, "  手册有更新，重新读："+d.show(filepath.Join(filepath.Dir(d.home), p)))
		}
	}
	if last > r[0].int("num") {
		fresh := []string{}
		for _, f := range d.facts(true) {
			if f.Num <= r[0].int("num") || f.Who == d.who || !d.serves(f, d.role) {
				continue
			}
			if f.Level == "withdrawn" {
				fresh = append(fresh, fmt.Sprintf("  作废：%s。%s", f.Title, shorten(f.Evidence, 100)))
			} else {
				fresh = append(fresh, f.line())
			}
		}
		if len(fresh) > 8 {
			fresh = append(fresh[:8], fmt.Sprintf("  还有 %d 条，运行 %s start --as %s 看全部", len(fresh)-8, RUN, d.who))
		}
		out = append(out, fresh...)
	}
	if last != r[0].int("num") || compact(books) != compact(before) {
		d.seen(last, books)
	}
	if len(out) == 0 {
		return ""
	}
	return "\n和你有关的更新\n" + strings.Join(out, "\n")
}

// tidy 是复盘时要整理的经验。
func (d *Desk) tidy(from float64) (out []string) {
	stale, open, general, count, fresh := []string{}, []string{}, []string{}, map[string]int{}, 0
	for _, f := range d.facts(false) {
		if f.At > from {
			fresh++
		}
		if f.Stale > 0 {
			stale = append(stale, f.line())
		} else if f.Level == "lead" {
			open = append(open, f.line())
		}
		if f.General && f.At > from {
			general = append(general, f.line())
		}
		for _, r := range f.Roles {
			count[r]++
		}
	}
	out = append(out, fmt.Sprintf("  新记或更新 %d 条", fresh))
	for _, x := range []struct {
		title string
		list  []string
	}{{"  可能过时，请对应岗位核对", stale}, {"  一直待核的", open}, {"  换个项目也成立的，建议带回 skill 源文件夹", general}} {
		if len(x.list) > 0 {
			out = append(append(out, fmt.Sprintf("%s（%d 条）", x.title, len(x.list))), x.list[:min(len(x.list), 15)]...)
		}
	}
	for _, r := range sortedKeys(count) {
		if count[r] > 25 && r != LIBRARY {
			out = append(out, fmt.Sprintf("  写给 %s 的有 %d 条，太多了，合并或作废一些", r, count[r]))
		}
	}
	return
}
