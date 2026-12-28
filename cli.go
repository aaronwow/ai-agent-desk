package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"time"
)

// RUN 是提示里写给 AI 看的命令。在 git worktree 里换成主项目那一份的完整路径。
var RUN = ".desk/" + exeName()

func exeName() string {
	if runtime.GOOS == "windows" {
		return "desk.exe"
	}
	return "desk"
}

func when(t float64) string {
	if t == 0 {
		return ""
	}
	return time.Unix(int64(t), 0).Format("01-02 15:04")
}

func span(s float64) string {
	switch {
	case s < 90:
		return fmt.Sprintf("%.0f 秒", s)
	case s < 600:
		return fmt.Sprintf("%d 分 %d 秒", int(s)/60, int(s)%60)
	case s < 5400:
		return fmt.Sprintf("%.0f 分钟", s/60)
	}
	return fmt.Sprintf("%.1f 小时", s/3600)
}

// ---- 参数 ----

type Args struct {
	cmd, who string
	pos      []string
	opt      map[string][]string
	line     []string // run 里 -- 后面的整段
}

func (a Args) has(k string) bool      { _, ok := a.opt[k]; return ok }
func (a Args) list(k string) []string { return a.opt[k] }
func (a Args) raw(k string) string {
	if v := a.opt[k]; len(v) > 0 {
		return v[0]
	}
	return ""
}
func (a Args) str(k string) string { return words2(a.raw(k)) }
func (a Args) num(k string) *int {
	if !a.has(k) {
		return nil
	}
	n, err := strconv.Atoi(a.raw(k))
	if err != nil {
		halt("--%s 要写整数", k)
	}
	return &n
}
func (a Args) at(i int) string {
	if i < len(a.pos) {
		return a.pos[i]
	}
	return ""
}

// words2 让长文字可以从标准输入（-）或文件（@文件）读。
func words2(v string) string {
	var data []byte
	var err error
	switch {
	case v == "-":
		data, err = io.ReadAll(os.Stdin)
	case strings.HasPrefix(v, "@"):
		data, err = os.ReadFile(v[1:])
	default:
		return v
	}
	if err != nil {
		halt("读不了 %s：%v", v, err)
	}
	return strings.TrimSpace(string(trimBOM(data)))
}

type Command struct {
	name, about string
	least, most int    // 位置参数个数
	usage       string // 位置参数的写法
	flags       string // 名字后面跟 ! 是开关，跟 + 是可以写多个，跟 * 是必填
	call        func(d *Desk, a Args) string
}

func (c Command) flag(name string) (kind string, ok bool) {
	for _, f := range strings.Fields(c.flags) {
		if strings.TrimRight(f, "!+*") == name {
			return strings.TrimPrefix(f, name), true
		}
	}
	return "", false
}

func (c Command) help() string {
	out := "用法：" + RUN + " " + strings.TrimSpace(c.name+" "+c.usage) + " --as 岗位"
	for _, f := range strings.Fields(c.flags) {
		name := strings.TrimRight(f, "!+*")
		text := map[bool]string{true: "--" + name, false: "--" + name + " " + hints[name]}[strings.HasSuffix(f, "!")]
		if strings.HasSuffix(f, "+") {
			text += " …"
		}
		if !strings.HasSuffix(f, "*") {
			text = "[" + text + "]"
		}
		out += "\n    " + text
	}
	return c.about + "\n" + out
}

var hints = map[string]string{"role": "岗位", "layer": "0至9，0最底层", "prio": "0至3，0最急", "goal": "目标", "accept": "怎么算完成", "needs": "T1", "scope": "文件或文件夹", "file": "JSON文件",
	"title": "标题", "add": "任务编号或路径", "drop": "任务编号或路径", "why": "理由", "did": "做了什么", "checked": "核对了什么和结果", "untested": "哪些没测，没有写无", "slow": "慢在哪，没有写无", "outside": "范围外改动的说明",
	"files": "有关的文件", "then": "下一步", "options": "可选答案", "task": "T1", "bounds": "适用范围", "evidence": "依据", "level": "confirmed|lead", "for": "用得上的岗位、部门或 all", "learned": "经验编号，没有写无", "new": "这个操作是什么", "seconds": "秒数",
	"kind": "flow|tool|prompt", "op": "操作名", "done": "结论", "port": "端口", "status": "状态", "dept": "部门", "q": "搜索文字"}

func parse(argv []string) (Command, Args) {
	a := Args{opt: map[string][]string{}}
	if len(argv) == 0 || slices.Contains([]string{"help", "-h", "--help"}, argv[0]) {
		var b strings.Builder
		fmt.Fprintf(&b, "任务管理。用法：%s 命令 --as 岗位。命令后加 --help 看写法\n", RUN)
		for _, c := range commands {
			fmt.Fprintf(&b, "\n  %-9s %s", c.name, c.about)
		}
		fmt.Println(b.String())
		os.Exit(0)
	}
	i := slices.IndexFunc(commands, func(c Command) bool { return c.name == argv[0] })
	if i < 0 {
		halt("没有 %s 这个命令。运行 %s help 看全部", argv[0], RUN)
	}
	c, rest := commands[i], argv[1:]
	a.cmd = c.name
	if c.name == "run" {
		if cut := slices.Index(rest, "--"); cut >= 0 {
			rest, a.line = rest[:cut], rest[cut+1:]
		}
	}
	for i := 0; i < len(rest); i++ {
		if rest[i] == "--help" || rest[i] == "-h" {
			fmt.Println(c.help())
			os.Exit(0)
		}
		if !strings.HasPrefix(rest[i], "--") {
			a.pos = append(a.pos, rest[i])
			continue
		}
		name, val, eq := strings.Cut(rest[i][2:], "=")
		kind, ok := c.flag(name)
		if name == "as" {
			kind, ok = "", true
		}
		if !ok {
			halt("%s 没有 --%s 这个选项\n%s", c.name, name, c.help())
		}
		vals := []string{}
		if eq {
			vals = append(vals, val)
		}
		for kind != "!" && !eq && i+1 < len(rest) && !strings.HasPrefix(rest[i+1], "--") {
			i++
			vals = append(vals, rest[i])
			if kind != "+" {
				break
			}
		}
		if kind != "!" && len(vals) == 0 {
			halt("--%s 后面要写内容", name)
		}
		a.opt[name] = append(a.opt[name], vals...)
	}
	a.who = a.raw("as")
	for _, f := range strings.Fields(c.flags) {
		if name, must := strings.CutSuffix(f, "*"); must && !a.has(name) {
			halt("还要写 --%s\n%s", name, c.help())
		}
	}
	if len(a.pos) < c.least || len(a.pos) > c.most {
		halt("参数个数不对。有空格的文字要用引号括起来\n%s", c.help())
	}
	return c, a
}

func items(text string) (out []Item) {
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		halt("要一个 JSON 数组，每项有 title、role、goal、accept：%v", err)
	}
	return
}

func readItems(name string) []Item {
	if name != "-" {
		name = "@" + name
	}
	return items(words2(name))
}

// ---- 显示 ----

func (d *Desk) roleName(id string) string {
	if r, ok := d.roles[id]; ok {
		return r.Name
	}
	return "岗位已不存在"
}

func (d *Desk) short(t Task) string {
	state := names[t.Status]
	if late := d.late(t.Num); t.Status == "todo" && len(late) > 0 {
		nums := []int{}
		for _, n := range late {
			nums = append(nums, n.Num)
		}
		state = "等前置 " + tids(nums)
	} else if t.Status == "todo" && d.shutGates()[t.Gate] {
		state = "等放行"
	}
	if t.Pinned > 0 {
		state += "（插队）"
	}
	if t.Status == "running" {
		state += " " + t.Holder
	}
	return fmt.Sprintf("T%-4d 层%d P%d %s  %s  [%s %s]", t.Num, t.Layer, t.Prio, state, t.Title, d.roleName(t.Role), t.Role)
}

func (d *Desk) lines(list []Task) (out []string) {
	for _, t := range list {
		out = append(out, "  "+d.short(t))
	}
	return
}

func or(s, empty string) string {
	if s == "" {
		return empty
	}
	return s
}

// handbooks 是这个岗位要读的手册。
func (d *Desk) handbooks(id string) (out []string) {
	for _, p := range d.bookPaths(id) {
		out = append(out, d.show(p))
	}
	return
}

func (d *Desk) bookPaths(id string) (out []string) {
	r := d.roles[id]
	switch id {
	case "lead":
		out = append(out, r.Doc)
		for _, s := range d.skills {
			out = append(out, filepath.Join(s.Dir, "SKILL.md"))
		}
	case "reviewer":
		out = append(out, r.Doc)
	default:
		out = append(out, filepath.Join(d.home, "prompts", "worker.md"))
		for _, x := range d.departments() {
			if x.ID == r.Dept && x.Doc != "" {
				out = append(out, x.Doc)
			}
		}
		if r.Doc != "" {
			out = append(out, r.Doc)
		}
	}
	for _, n := range []string{"all", id} { // 项目自己补充的规则
		if p := filepath.Join(d.home, "notes", n+".md"); exists(p) {
			out = append(out, p)
		}
	}
	return
}

// show 在主项目里写短路径，在 git worktree 里写完整路径。
func (d *Desk) show(path string) string {
	if d.root == filepath.Dir(d.home) {
		return d.rel(path)
	}
	return filepath.ToSlash(path)
}

func (d *Desk) spent(num int) string {
	x, out := d.times(num), []string{}
	for _, p := range []struct {
		name string
		v    float64
	}{{"等人领", x.Wait}, {"制作", x.Work}, {"等验收", x.Review}, {"停着", x.Stopped}} {
		if p.v >= 1 {
			out = append(out, p.name+" "+span(p.v))
		}
	}
	if len(out) == 0 {
		out = append(out, "不到 1 秒")
	}
	if x.Machine > 0 {
		out = append(out, "其中机器操作 "+span(x.Machine))
	}
	if x.Queue >= 1 {
		out = append(out, "排队等机器 "+span(x.Queue))
	}
	if x.Returned > 0 {
		out = append(out, fmt.Sprintf("退回 %d 次", x.Returned))
	}
	return strings.Join(out, "　")
}

func (d *Desk) brief(t Task, full bool) string {
	out := []string{fmt.Sprintf("T%d %s", t.Num, t.Title)}
	state := names[t.Status]
	if t.Status == "running" {
		state += "，在 " + t.Holder + " 手上"
	}
	out = append(out, fmt.Sprintf("状态：%s　层次 %d　优先级 P%d　岗位：%s（%s）", state, t.Layer, t.Prio, d.roleName(t.Role), t.Role))
	if t.Reason != "" {
		out = append(out, "要注意："+t.Reason)
	}
	out = append(out, "", "目标", or(t.Goal, "（没写）"), "", "怎么算完成", or(t.Accept, "（没写，领取前要补）"), "",
		"可以改的范围："+or(strings.Join(t.Scope, "、"), "（还没定，领取时用 --scope 写）"))
	if t.Gate != "" {
		out = append(append(out, "", "放行"), d.gateLines(t.Gate)...)
	}
	if l := d.needs(t.Num); len(l) > 0 {
		out = append(out, "", "前置")
		for _, n := range l {
			line := fmt.Sprintf("  T%d %s（%s）", n.Num, n.Title, names[n.Status])
			if r := n.result(); n.Status == "done" && r.Did != "" {
				line += "\n    成果：" + shorten(r.Did, 300) + "\n    没测：" + shorten(r.Untested, 200)
			}
			out = append(out, line)
		}
	}
	if l := d.unlocks(t.Num); len(l) > 0 {
		out = append(out, "", "等着它的："+ids(l))
	}
	if _, ok := d.roles[t.Role]; ok && t.Role != "lead" {
		out = append(out, "", "手册："+strings.Join(d.handbooks(t.Role), "、"))
	}
	if t.Status != "done" && t.Status != "closed" {
		if l := d.near(t); len(l) > 0 {
			out = append(append(out, "", "有关的经验，动手前先看"), factLines(l, 10)...)
		}
	}
	if l := d.notes(t.Num); len(l) > 0 {
		head, from := "记录", 0
		if !full && len(l) > 6 {
			from = len(l) - 6
			head += fmt.Sprintf("（最近 6 条，共 %d 条，加 --full 看全部）", len(l))
		}
		out = append(out, "", head)
		for _, n := range l[from:] {
			out = append(out, fmt.Sprintf("  %s %s %s：%s", when(n.num("at")), n.str("who"), n.str("kind"), strings.ReplaceAll(n.str("body"), "\n", "\n    ")))
		}
	}
	if t.Result != "" && (t.Status == "review" || t.Status == "done") {
		r := t.result()
		out = append(out, "", fmt.Sprintf("改过的文件（%d）：%s", len(r.Files), strings.Join(r.Files[:min(len(r.Files), 40)], "、")))
		if len(r.Outside) > 0 {
			out = append(out, fmt.Sprintf("范围外的 %d 个：%s。说明：%s", len(r.Outside), strings.Join(r.Outside[:min(len(r.Outside), 20)], "、"), r.OutsideWhy))
		}
		if len(r.Shared) > 0 {
			out = append(out, "公用文件也有变化，没写进范围，提交前看清是谁改的："+strings.Join(r.Shared, "、"))
		}
		out = append(out, "耗时："+d.spent(t.Num), "慢在哪："+r.Slow)
		for _, f := range d.facts(false) {
			if f.Task == t.Num || slices.Contains(r.Learned, fmt.Sprintf("K%d", f.Num)) {
				out = append(out, "记下的经验 "+f.full())
			}
		}
		for _, w := range r.Waived {
			out = append(out, fmt.Sprintf("规则例外 %s:%d %s", w.Path, w.Line, w.Why))
		}
		for _, x := range r.Runs {
			out = append(out, fmt.Sprintf("自动检查通过：%s（%s）", x.Name, span(x.Seconds)))
		}
	}
	for _, q := range d.asks("", t.Num) {
		out = append(out, fmt.Sprintf("还没答复的提问 Q%d：%s", q.int("num"), q.str("question")))
	}
	return strings.Join(out, "\n")
}

// message 是派工消息，可以直接发给那个岗位的对话。
func (d *Desk) message(t Task) string {
	return fmt.Sprintf("你是本项目的%s，岗位编号 %s。请做 T%d：%s。\n先运行 %s start --as %s 并读它列出的手册，再运行 %s take T%d --as %s。\n做到 finish 就停下，验收由负责人安排。别的问题只提任务，不动手。要拍板的事用 ask 交给负责人。",
		d.roleName(t.Role), t.Role, t.Num, t.Title, RUN, t.Role, RUN, t.Num, t.Role)
}

func (d *Desk) summary() string {
	out := []string{}
	for _, s := range []string{"running", "review", "todo", "proposed", "blocked", "paused", "done", "closed"} {
		if n := len(d.tasks(s)); n > 0 {
			out = append(out, fmt.Sprintf("%s %d", names[s], n))
		}
	}
	if len(out) == 0 {
		return "还没有任务"
	}
	line := strings.Join(out, "　")
	if s := d.stats(); s.Days != nil {
		line += fmt.Sprintf("\n最近每天完成 %.1f 项，按这个速度剩下的约 %.1f 天。只算已经列出来的任务", *s.PerDay, *s.Days)
	}
	return line
}

// overview 是负责人现在能推进的全部事情，几类可以同时进行。
func (d *Desk) overview() string {
	if len(d.tasks()) == 0 {
		out := "还没有任务。照 " + d.show(filepath.Join(d.home, "prompts", "setup.md")) + " 跟用户把要做的事定下来，再建任务"
		for _, s := range d.skills {
			if s.Plan != "" {
				out += "\n" + s.Name + " 带有起步计划，方向定了以后可以用 " + RUN + " seed --as lead 建第一批任务再改"
			}
		}
		return out
	}
	out := []string{}
	add := func(title string, list []string) {
		if len(list) > 0 {
			out = append(append(out, title), list...)
		}
	}
	add("先答复岗位的提问", d.askLines("lead"))
	add("等验收", d.lines(d.tasks("review")))
	out = append(out, d.dues()...)
	open, held := d.ready()
	title := "可以同时开工（范围互不重叠的才能一起派）"
	if d.full() {
		title = fmt.Sprintf("可以开工，但同时在做的已到上限 %d 项，等一项交付", d.conf.MaxRunning)
	}
	add(title, d.lines(open))
	add("正在做", d.lines(d.tasks("running")))
	wait := []string{}
	for _, t := range d.queue() {
		if why := held[t.Num]; why != "" {
			wait = append(wait, fmt.Sprintf("  T%d %s：%s", t.Num, t.Title, why))
		}
	}
	add("等别人改完文件", wait)
	if shut := sortedKeys(d.shutGates()); len(shut) > 0 {
		add("等放行，放行前谁都领不了", d.gateLines(shut...))
	}
	add("待定的提议，决定做不做", d.lines(d.tasks("proposed")))
	add("等用户答复", d.askLines("user"))
	if len(out) == 0 {
		if len(d.tasks("blocked", "paused", "todo")) > 0 {
			return "没有能开工的任务，看看卡住、暂停和等前置的"
		}
		return "任务都做完了"
	}
	return strings.Join(out, "\n")
}

func (d *Desk) askLines(target string) (out []string) {
	for _, q := range d.asks(target, 0) {
		who := "问负责人 "
		if q.str("target") == "user" {
			who = "问用户 "
		}
		line := fmt.Sprintf("  Q%d %s%s", q.int("num"), who, q.str("who"))
		if n := q.int("task"); n > 0 {
			line += fmt.Sprintf(" T%d", n)
		}
		line += "：" + q.str("question")
		if s := q.str("why"); s != "" {
			line += "\n      原因：" + s
		}
		var opts []string
		if json.Unmarshal([]byte(q.str("options")), &opts); len(opts) > 0 {
			line += "\n      可选：" + strings.Join(opts, " / ")
		}
		out = append(out, line)
	}
	return
}

// duty 是某个岗位现在该做什么。
func (d *Desk) duty() string {
	for _, t := range d.tasks("running") {
		if t.Holder == d.who {
			return "你手上有任务，接着做：\n\n" + d.brief(t, false)
		}
	}
	out := []string{}
	if l := d.tasks("review"); d.roles[d.role].Review && len(l) > 0 {
		out = append(append(out, "等验收"), d.lines(l)...)
	}
	open, held := d.ready()
	mine := slices.DeleteFunc(open, func(t Task) bool { return t.Role != d.role })
	if len(mine) > 0 {
		out = append(append(out, "你可以领的任务，按先后"), d.lines(mine)...)
		out = append(out, fmt.Sprintf("运行 %s take T%d --as %s", RUN, mine[0].Num, d.who))
	}
	for _, t := range d.queue() {
		if t.Role == d.role && held[t.Num] != "" {
			out = append(out, fmt.Sprintf("T%d %s 要等：%s", t.Num, t.Title, held[t.Num]))
		}
	}
	if len(out) == 0 {
		return "现在没有你能领的任务。用户在这个对话里直接交代了事情，就先用 add --from-user 建任务再领"
	}
	return strings.Join(out, "\n")
}

func (d *Desk) roleTable() string {
	out := []string{}
	known := map[string]bool{}
	for _, x := range append([]Dept{{Title: "通用"}}, d.departments()...) {
		known[x.ID] = true
		out = append(out, x.Title)
		for _, id := range d.order {
			if r := d.roles[id]; r.Dept == x.ID {
				line := fmt.Sprintf("  %-22s%s", r.ID, r.Name)
				if r.Review {
					line += "（可验收）"
				}
				out = append(out, line)
			}
		}
	}
	for _, id := range d.order {
		if r := d.roles[id]; !known[r.Dept] {
			out = append(out, fmt.Sprintf("  %-22s%s（部门 %s 没登记）", r.ID, r.Name, r.Dept))
		}
	}
	return strings.Join(out, "\n")
}

func (d *Desk) begin() string {
	out := []string{}
	if d.who == "" {
		if len(d.tasks()) == 0 {
			return "项目刚接入任务系统。没有特别说明时你就是负责人，运行 " + RUN + " start --as lead"
		}
		return "先选身份：用户没有特别说明时是负责人，用 --as lead。做具体的事用对应的岗位编号。\n" + d.roleTable()
	}
	out = append(out, fmt.Sprintf("你是%s（%s）。", d.roles[d.role].Name, d.who), "先读这些手册，已读过的跳过：")
	books := d.handbooks(d.role)
	for _, p := range books {
		out = append(out, "  "+p)
	}
	for _, s := range d.skills {
		if doc := d.show(filepath.Join(s.Dir, "SKILL.md")); !slices.Contains(books, doc) {
			out = append(out, fmt.Sprintf("  用得上再读：%s　%s", doc, s.About))
		}
	}
	if l := d.knows(d.role); len(l) > 0 {
		out = append(append(out, "", "这个岗位在本项目积累的经验，跟手册一起读"), factLines(l, showFacts)...)
	}
	d.seen(d.lastFact(), d.bookSums())
	if d.role == "lead" {
		return strings.Join(append(out, "", d.summary(), "", d.overview()), "\n")
	}
	return strings.Join(append(out, "", d.duty()), "\n")
}

func (d *Desk) opTable(rows []Row) (out []string) {
	for _, r := range rows {
		line := fmt.Sprintf("  %s（%s）　%d 次　共 %s", r.str("title"), r.str("op"), r.int("n"), span(r.num("total")))
		if m := r.num("median"); m > 0 {
			line += "　一般 " + span(m)
		}
		if w := r.num("waited"); w >= 1 {
			line += "　排队 " + span(w)
		}
		if r.int("failed") > 0 {
			line += fmt.Sprintf("　失败 %d 次浪费 %s", r.int("failed"), span(r.num("lost")))
		}
		if s := r.num("slower"); s > 0 {
			line += "　最近一次变慢到 " + span(s)
		}
		if l := r.num("limit"); l > 0 && r.num("median") > l {
			line += "　超过上限 " + span(l)
		}
		out = append(out, line)
	}
	return
}

func (d *Desk) improveLine(i Row) string {
	line := fmt.Sprintf("  I%d %s [%s] %s（%s）", i.int("num"), map[string]string{"proposed": "待定", "trying": "试行中", "kept": "已采用", "dropped": "未采用"}[i.str("status")],
		map[string]string{"flow": "流程", "tool": "工具", "prompt": "提示词"}[i.str("kind")], i.str("title"), i.str("who"))
	after := i.num("after")
	if i["ended"] == nil && i.str("op") != "" && i["started"] != nil {
		after = middle(d.recent(i.str("op"), i.num("started"), 10))
	}
	if b := i.num("before"); b > 0 {
		line += "　改前 " + span(b)
	}
	if after > 0 {
		line += "　改后 " + span(after)
	}
	if r := i.str("result"); r != "" {
		line += "\n      " + r
	}
	return line
}

func (d *Desk) retroText() string {
	d.chief("复盘")
	from := d.lastRetro()
	type one struct {
		t Task
		x Times
	}
	list, sum := []one{}, Times{}
	for _, r := range d.rows("select distinct task from event where action='accept' and at>?", from) {
		o := one{d.get(r.int("task")), d.times(r.int("task"))}
		list = append(list, o)
		sum.Work, sum.Review, sum.Stopped, sum.Machine, sum.Queue = sum.Work+o.x.Work, sum.Review+o.x.Review, sum.Stopped+o.x.Stopped, sum.Machine+o.x.Machine, sum.Queue+o.x.Queue
	}
	slices.SortStableFunc(list, func(a, b one) int { return int(b.x.Work - a.x.Work) })
	out := []string{fmt.Sprintf("上次复盘：%s，之后完成 %d 项", or(when(from), "还没有过"), len(list)), "", "时间花在哪（按总用时）"}
	table := d.opTable(d.ops(from))
	if len(table) == 0 {
		table = []string{"  没有计时"}
	}
	out = append(out, table...)
	if len(list) > 0 {
		out = append(out, "", fmt.Sprintf("任务合计：制作 %s，其中机器操作 %s，排队等机器 %s。等验收 %s，停着 %s", span(sum.Work), span(sum.Machine), span(sum.Queue), span(sum.Review), span(sum.Stopped)), "", "用时最长的任务")
		back, slow := []string{}, []string{}
		for i, o := range list {
			if i < 5 {
				out = append(out, fmt.Sprintf("  T%d %s：%s", o.t.Num, o.t.Title, d.spent(o.t.Num)))
			}
			if o.x.Returned > 0 {
				for _, n := range d.notes(o.t.Num) {
					if n.str("kind") == "退回" {
						back = append(back, fmt.Sprintf("  T%d %s：%s", o.t.Num, o.t.Title, shorten(n.str("body"), 200)))
					}
				}
			}
			if s := o.t.result().Slow; s != "" && s != NONE {
				slow = append(slow, fmt.Sprintf("  T%d：%s", o.t.Num, s))
			}
		}
		if len(back) > 0 {
			out = append(append(out, "", "退回过的"), back...)
		}
		if len(slow) > 0 {
			out = append(append(out, "", "交付时写的慢在哪"), slow...)
		}
	}
	q := d.rows("select count(*) n,coalesce(sum(target='user'),0) u from ask where at>?", from)[0]
	out = append(out, "", fmt.Sprintf("提问 %d 个，其中问用户 %d 个", q.int("n"), q.int("u")), "", "岗位经验")
	out = append(append(out, d.tidy(from)...), "", "待处理的改进")
	l := d.improves(false)
	for _, i := range l {
		out = append(out, d.improveLine(i))
	}
	if len(l) == 0 {
		out = append(out, "  没有")
	}
	return strings.Join(append(out, "", "照 "+d.show(filepath.Join(d.home, "prompts", "improve.md"))+" 处理，最后运行 "+RUN+" retro --done \"结论\" --as lead"), "\n")
}

// timed 运行一条命令并计时，输出和退出码原样保留。
func (d *Desk) timed(a Args) string {
	d.named()
	op := a.at(0)
	d.known(op, a.raw("new"))
	if (len(a.line) == 0) == !a.has("seconds") {
		halt("在 -- 后面写要运行的命令，例如 run build -- npm run build。在别处做完的用 --seconds 补记")
	}
	code, took, waited := 0, 0.0, 0.0
	if a.has("seconds") {
		v, err := strconv.ParseFloat(a.raw("seconds"), 64)
		if err != nil || v < 0 {
			halt("--seconds 要写秒数")
		}
		took = v
		if a.has("failed") {
			code = 1
		}
	} else {
		free, w := d.queueUp(op)
		waited = w
		cmd := exec.Command(a.line[0], a.line[1:]...)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		start := now()
		err := cmd.Run()
		took = now() - start
		free()
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			code = exit.ExitCode()
		} else if err != nil {
			halt("运行不了：%v", err)
		}
	}
	d.clock(op, took, waited, code == 0, d.current(), strings.Join(a.line, " "), a.raw("new"))
	warn := ""
	if _, usual, slow := d.slower(op); slow && code == 0 {
		warn = "。比平时的 " + span(usual) + " 慢很多"
	}
	if l := d.conf.Limits[op]; l > 0 && took > l {
		warn += "。超过上限 " + span(l)
	}
	if warn != "" {
		warn += "。看看原因，交付时写进 --slow"
	}
	fmt.Fprintf(os.Stderr, "[计时] %s %s，%s%s\n", op, span(took), map[bool]string{true: "成功", false: "失败"}[code == 0], warn)
	d.db.Close()
	os.Exit(code)
	return ""
}

func (d *Desk) doctor() string {
	out, bad := []string{}, false
	line := func(ok bool, text string) {
		bad = bad || !ok
		out = append(out, map[bool]string{true: "正常　", false: "有问题 "}[ok]+text)
	}
	line(d.rows("pragma integrity_check")[0].str("integrity_check") == "ok" && len(d.rows("pragma foreign_key_check")) == 0, "任务数据完整")
	linked := len(d.conf.Attached) > 0
	for n := range d.conf.Attached {
		data, _ := os.ReadFile(filepath.Join(filepath.Dir(d.home), n))
		linked = linked && strings.Contains(string(data), BEGIN)
	}
	line(linked, "引用写在 "+or(strings.Join(sortedKeys(d.conf.Attached), "、"), "（没有接入，运行 attach）"))
	lost := []Task{}
	for _, t := range d.tasks(unfinished...) {
		if _, ok := d.roles[t.Role]; !ok {
			lost = append(lost, t)
		}
	}
	line(len(lost) == 0, "每个任务的岗位都存在"+ids(lost))
	_, git := d.prefix()
	line(git, "项目在 git 里，交付时能自动核对改了哪些文件")
	folders, _ := filepath.Glob(filepath.Join(d.home, "skills", "*"))
	for _, f := range folders {
		if s, err := os.Stat(f); err == nil && s.IsDir() && !exists(filepath.Join(f, "SKILL.md")) {
			line(false, d.rel(f)+" 里没有 SKILL.md，不会生效。文件夹是不是多套了一层")
		}
	}
	loaded := []string{}
	for _, s := range d.skills {
		loaded = append(loaded, s.Name)
	}
	out = append(out, fmt.Sprintf("规则 %d 组，岗位 %d 个，skill：%s", len(d.rules()), len(d.roles), or(strings.Join(loaded, "、"), NONE)))
	if bad {
		halt("%s", strings.Join(out, "\n"))
	}
	return strings.Join(out, "\n")
}

// ---- 命令表 ----

var commands []Command

func init() {
	show := func(d *Desk, key string) string { return d.short(d.task(key)) }
	// 只要一个编号和一段理由的命令
	why := func(name, about string, call func(d *Desk, key, why string)) Command {
		return Command{name, about, 2, 2, "T1 理由", "", func(d *Desk, a Args) string { call(d, a.at(0), words2(a.at(1))); return show(d, a.at(0)) }}
	}
	halfway := func(name, about string) Command {
		return Command{name, about, 2, 2, "T1 停在哪", "then*", func(d *Desk, a Args) string {
			d.halfway(a.at(0), name, words2(a.at(1)), a.str("then"))
			return show(d, a.at(0))
		}}
	}
	verdict := func(name, about, usage string, pass bool) Command {
		return Command{name, about, 2, 2, usage, "", func(d *Desk, a Args) string {
			d.verdict(a.at(0), pass, words2(a.at(1)))
			if d.role == "lead" {
				return show(d, a.at(0)) + "\n\n" + d.overview()
			}
			return show(d, a.at(0))
		}}
	}
	commands = []Command{
		{"init", "把任务系统装进当前文件夹，或升级已装的", 0, 0, "", "", nil},
		{"start", "开工第一步：看身份、手册和能做什么", 0, 0, "", "", func(d *Desk, a Args) string { return d.begin() }},
		{"next", "现在能推进的事", 0, 0, "", "", func(d *Desk, a Args) string {
			if d.who == "" || d.isChief() {
				return d.overview()
			}
			return d.duty()
		}},
		{"status", "各状态数量和速度", 0, 0, "", "", func(d *Desk, a Args) string { return d.summary() }},
		{"list", "列任务", 0, 0, "", "status+ role dept layer q", listTasks},
		{"show", "任务单", 1, 1, "T1", "full!", func(d *Desk, a Args) string { return d.brief(d.task(a.at(0)), a.has("full")) }},
		{"roles", "岗位表", 0, 0, "", "", func(d *Desk, a Args) string { return d.roleTable() }},
		{"send", "写出派工消息，由你发给那个岗位的对话", 1, 1, "T1", "", func(d *Desk, a Args) string {
			d.debt()
			t := d.task(a.at(0))
			d.checkGate(t)
			return d.message(t)
		}},

		{"add", "建任务。负责人建的直接待做，岗位建的是提议", 0, 1, "标题", "role goal accept layer prio needs+ scope+ gate file from-user!", func(d *Desk, a Args) string {
			list := []Item{}
			if a.has("file") {
				list = readItems(a.raw("file"))
			} else {
				list = append(list, Item{Title: words2(a.at(0)), Role: a.raw("role"), Goal: a.str("goal"), Accept: a.str("accept"), Layer: a.num("layer"), Prio: a.num("prio"), Needs: a.list("needs"), Scope: a.list("scope"), Gate: a.str("gate")})
			}
			made := d.add(list, a.has("from-user"))
			out := strings.Join(d.lines(made), "\n")
			if len(made) > 0 && made[0].Status == "proposed" {
				out += "\n已交给负责人决定做不做"
			}
			return out
		}},
		{"seed", "用 skill 的起步计划建第一批任务", 0, 0, "", "", func(d *Desk, a Args) string {
			d.chief("建起步计划")
			if len(d.tasks()) > 0 {
				halt("已经有任务了，起步计划只能用在空项目上")
			}
			list := []Item{}
			for _, s := range d.skills {
				if s.Plan != "" {
					list = append(list, readItems(filepath.Join(s.Dir, s.Plan))...)
				}
			}
			if len(list) == 0 {
				halt("没有带起步计划的 skill")
			}
			return strings.Join(d.lines(d.add(list, false)), "\n")
		}},
		{"edit", "改任务内容", 1, 1, "T1", "title goal accept role layer prio", func(d *Desk, a Args) string {
			set := map[string]any{}
			for _, k := range []string{"title", "goal", "accept", "role"} {
				if a.has(k) {
					set[k] = a.str(k)
				}
			}
			for _, k := range []string{"layer", "prio"} {
				if v := a.num(k); v != nil {
					set[k] = *v
				}
			}
			d.edit(a.at(0), set)
			return show(d, a.at(0))
		}},
		{"need", "改前置", 1, 1, "T1", "add+ drop+", func(d *Desk, a Args) string {
			d.need(a.at(0), a.list("add"), a.list("drop"))
			return show(d, a.at(0))
		}},
		{"gate", "放行：不写名称就列出。没放行时，挂在上面的任务领不了", 0, 1, "名称", "add+ drop+ open close", func(d *Desk, a Args) string {
			if len(a.pos) == 0 {
				return or(strings.Join(d.gateLines(), "\n"), "没有要放行的")
			}
			d.gate(a.at(0), a.list("add"), a.list("drop"), a.str("open"), a.str("close"))
			return strings.Join(d.gateLines(strings.TrimSpace(a.at(0))), "\n")
		}},
		{"approve", "采纳提议", 1, 1, "T1", "", func(d *Desk, a Args) string { d.approve(a.at(0)); return show(d, a.at(0)) }},
		why("pick", "插队，排到最前", (*Desk).pick),
		why("pause", "暂停", (*Desk).pause),
		why("resume", "恢复暂停或卡住的", (*Desk).resume),
		why("close", "关闭，不再做", (*Desk).shut),
		why("reopen", "重新打开", (*Desk).reopen),
		{"merge", "把其他任务并进来", 2, 99, "T1 T2 …", "why*", func(d *Desk, a Args) string { d.merge(a.at(0), a.pos[1:], a.str("why")); return show(d, a.at(0)) }},
		{"split", "拆成几项，原项保留总验收", 2, 2, "T1 JSON文件", "why*", func(d *Desk, a Args) string {
			return strings.Join(d.lines(d.split(a.at(0), readItems(a.at(1)), a.str("why"))), "\n")
		}},

		{"take", "领取，不写编号就领本岗位排最前的", 0, 1, "T1", "scope+", func(d *Desk, a Args) string { return d.brief(d.take(a.at(0), a.list("scope")), false) }},
		{"note", "记进展", 2, 2, "T1 进展", "", func(d *Desk, a Args) string { d.note(a.at(0), words2(a.at(1))); return "已记下" }},
		{"scope", "增减可以改的范围", 1, 1, "T1", "add+ drop+ why", func(d *Desk, a Args) string {
			return "可以改：" + strings.Join(d.scope(a.at(0), a.list("add"), a.list("drop"), a.str("why")), "、")
		}},
		{"who", "这些文件正在被谁改，给脚本用时加 --json", 1, 9999, "文件 …", "json!", func(d *Desk, a Args) string {
			rows, out := d.editing(a.pos), []string{}
			if a.has("json") {
				return compact(rows)
			}
			for _, r := range rows {
				line := r["path"].(string) + "："
				for _, t := range r["by"].([]Row) {
					line += fmt.Sprintf("%s %s（%s）", t.str("task"), t.str("title"), t.str("holder"))
				}
				if len(r["by"].([]Row)) == 0 {
					line += "没人在改"
				}
				if r["shared"].(bool) {
					line += "，公用文件"
				}
				out = append(out, line)
			}
			return strings.Join(out, "\n")
		}},
		{"changes", "这项任务改了哪些文件", 1, 1, "T1", "", func(d *Desk, a Args) string {
			t := d.task(a.at(0))
			files, ok := d.touched(t)
			if !ok {
				return "没有 git 基线，算不出改过的文件"
			}
			own, extra, _ := d.divide(t, files)
			out := []string{}
			for _, f := range own {
				out = append(out, "  "+f)
			}
			for _, f := range extra {
				out = append(out, "范围外 "+f)
			}
			return or(strings.Join(out, "\n"), "没有改动")
		}},
		{"lint", "规则检查，不写路径就查全部", 0, 999, "路径 …", "", func(d *Desk, a Args) string {
			paths := a.pos
			if len(paths) == 0 {
				paths = d.tracked()
			}
			bad, waived := d.lint(paths)
			out := []string{}
			for _, w := range waived {
				out = append(out, fmt.Sprintf("例外 %s:%d %s", w.Path, w.Line, w.Why))
			}
			out = append(out, fmt.Sprintf("违规 %d 处，例外 %d 处", len(bad), len(waived)))
			if len(bad) > 0 {
				halt("%s\n%s", report(bad), strings.Join(out, "\n"))
			}
			return strings.Join(out, "\n")
		}},
		{"finish", "交付", 1, 1, "T1", "did* checked* untested* slow* learned* outside files+", func(d *Desk, a Args) string {
			r := d.finish(a.at(0), Result{Did: a.str("did"), Checked: a.str("checked"), Untested: a.str("untested"), Slow: a.str("slow"), OutsideWhy: a.str("outside")}, a.str("learned"), a.list("files"))
			out := fmt.Sprintf("已交付，等验收。改了 %d 个文件\n耗时：%s", len(r.Files), d.spent(number(a.at(0), "T")))
			if len(r.Waived) > 0 {
				out += fmt.Sprintf("\n规则例外 %d 处，验收时会核对", len(r.Waived))
			}
			if l := d.touchedBy(number(a.at(0), "T"), r.Files); len(l) > 0 {
				out += "\n\n这些经验说的文件你刚改过，现在就核对，你最清楚变了什么。还成立用 recheck，变了用 learn --update\n" + strings.Join(factLines(l, 10), "\n")
			}
			return out + "\n验收由负责人安排"
		}},
		halfway("handoff", "停手交回，以后接着做"),
		halfway("block", "标为卡住"),
		verdict("accept", "验收通过", "T1 核对了什么、怎么核对的", true),
		verdict("return", "退回重做", "T1 哪条不成立、要改成什么样", false),

		{"ask", "提问，默认交给负责人", 1, 1, "问题", "why options+ task user!", func(d *Desk, a Args) string {
			n := d.ask(words2(a.at(0)), a.str("why"), a.list("options"), a.raw("task"), a.has("user"))
			return fmt.Sprintf("已登记 Q%d，等%s答复。能继续的部分先做", n, map[bool]string{true: "用户", false: "负责人"}[a.has("user")])
		}},
		{"asks", "还没答复的提问", 0, 0, "", "", func(d *Desk, a Args) string {
			return or(strings.Join(d.askLines(""), "\n"), "没有等答复的提问")
		}},
		{"answer", "答复", 2, 2, "Q1 答复", "from-user!", func(d *Desk, a Args) string {
			d.answer(a.at(0), words2(a.at(1)), a.has("from-user"))
			return "已答复"
		}},
		{"escalate", "转给用户决定", 2, 2, "Q1 理由", "", func(d *Desk, a Args) string { d.escalate(a.at(0), words2(a.at(1))); return "已转给用户" }},
		{"learn", "记一条以后还用得上的经验，或用 --file 一次记一批", 0, 3, "关键词 标题 内容", "for+ evidence files+ bounds level task general! update! file", func(d *Desk, a Args) string {
			if a.has("file") {
				list := []Lesson{}
				if err := json.Unmarshal([]byte(words2("@"+a.raw("file"))), &list); err != nil {
					halt("要一个 JSON 数组，每条有 key、title、body、evidence、for、files：%v", err)
				}
				return fmt.Sprintf("已记下 %d 条", d.learnAll(list))
			}
			if len(a.pos) != 3 {
				halt("要写关键词、标题、内容三样")
			}
			n := d.learn(Lesson{Key: a.at(0), Title: a.at(1), Body: words2(a.at(2)), Bounds: a.str("bounds"), Evidence: a.str("evidence"), Level: a.raw("level"), Task: a.raw("task"),
				Roles: a.list("for"), Files: a.list("files"), General: a.has("general"), Update: a.has("update")})
			f, _ := d.fact(fmt.Sprintf("K%d", n))
			return fmt.Sprintf("已记下 K%d，写给 %s，他们下次运行命令时会看到", n, strings.Join(f.Roles, "、"))
		}},
		{"recheck", "重新核对一条经验，不成立就作废", 2, 2, "K3 怎么核对的", "drop!", func(d *Desk, a Args) string {
			f := d.recheck(a.at(0), words2(a.at(1)), a.has("drop"))
			if f.Level == "withdrawn" {
				return "已作废：" + f.Title
			}
			return fmt.Sprintf("已更新为 K%d：%s", f.Num, f.Title)
		}},
		{"recall", "查经验", 0, 99, "关键词或 K3 …", "", func(d *Desk, a Args) string {
			rows, out := d.recall(strings.Join(a.pos, " ")), []string{}
			for _, f := range rows[:min(len(rows), 30)] {
				out = append(out, f.full())
			}
			if len(rows) > 30 {
				out = append(out, fmt.Sprintf("共 %d 条，加关键词缩小", len(rows)))
			}
			return or(strings.Join(out, "\n"), "没有查到")
		}},

		{"run", "运行慢操作并计时，重操作自动排队", 1, 1, "操作名 [选项] -- 命令", "new seconds failed!", (*Desk).timed},
		{"queue", "重操作谁在跑、谁在排", 0, 0, "", "", func(d *Desk, a Args) string { return d.queueText() }},
		{"times", "时间去向，写任务编号就只看那一项", 0, 1, "T1", "", func(d *Desk, a Args) string {
			if len(a.pos) == 0 {
				return or(strings.Join(d.opTable(d.ops(0)), "\n"), "还没有计时")
			}
			t := d.task(a.at(0))
			out := []string{d.short(t), d.spent(t.Num)}
			for _, r := range d.rows("select * from run where task=? order by num", t.Num) {
				out = append(out, "  "+when(r.num("at"))+" "+r.str("op")+" "+span(r.num("seconds"))+map[bool]string{true: " 失败"}[r.int("ok") == 0])
			}
			return strings.Join(out, "\n")
		}},
		{"improve", "提改进建议，不写内容就列出待处理的", 0, 1, "哪里慢，建议怎么改", "kind op all!", func(d *Desk, a Args) string {
			if len(a.pos) > 0 {
				return fmt.Sprintf("已登记 I%d，由负责人决定试不试", d.suggest(words2(a.at(0)), a.raw("kind"), a.raw("op")))
			}
			out := []string{}
			for _, i := range d.improves(a.has("all")) {
				out = append(out, d.improveLine(i))
			}
			return or(strings.Join(out, "\n"), "没有待处理的改进")
		}},
		{"try", "开始试行一条改进", 1, 1, "I1", "", func(d *Desk, a Args) string { d.attempt(a.at(0)); return "开始试行，改之前的耗时已记下" }},
		{"settle", "试行结果：采用或不采用", 2, 2, "I1 理由", "keep! drop!", func(d *Desk, a Args) string {
			if a.has("keep") == a.has("drop") {
				halt("写 --keep 采用，或 --drop 不采用")
			}
			i := d.settle(a.at(0), a.has("keep"), words2(a.at(1)))
			out := map[bool]string{true: "已采用", false: "未采用"}[a.has("keep")]
			if i.num("before") > 0 && i.num("after") > 0 {
				out += fmt.Sprintf("。改前 %s，改后 %s，改后样本 %d 次", span(i.num("before")), span(i.num("after")), i.int("count"))
			}
			return out
		}},
		{"retro", "复盘材料，写 --done 登记结论", 0, 0, "", "done", func(d *Desk, a Args) string {
			if a.has("done") {
				d.retro(a.str("done"))
				return "复盘已登记\n" + d.overview()
			}
			return d.retroText()
		}},

		{"serve", "打开看板", 0, 0, "", "port no-open!", func(d *Desk, a Args) string {
			port := d.conf.Port
			if p := a.num("port"); p != nil {
				port = *p
			}
			d.db.Close()
			serve(port, !a.has("no-open"))
			return ""
		}},
		{"backup", "备份任务数据", 1, 1, "文件", "", func(d *Desk, a Args) string {
			if exists(a.at(0)) {
				halt("文件已存在，换个名字")
			}
			_, err := d.db.Exec("vacuum into ?", a.at(0))
			must(err)
			return "已备份到 " + a.at(0)
		}},
		{"doctor", "检查安装是否正常", 0, 0, "", "", func(d *Desk, a Args) string { return d.doctor() }},
		{"attach", "在 AGENTS.md 里加上引用", 0, 0, "", "", func(d *Desk, a Args) string { return "引用写在：" + strings.Join(attach(d.home), "、") }},
		{"detach", "移除引用，恢复原文", 0, 0, "", "", func(d *Desk, a Args) string {
			return or(strings.Join(detach(d.home), "\n"), "没有接入，不用移除") + "\n任务记录还在 .desk/data。整个不要了就删掉 .desk 文件夹"
		}},
	}
}

func listTasks(d *Desk, a Args) string {
	status := a.list("status")
	if len(status) == 0 {
		status = unfinished
	}
	for _, s := range status {
		if names[s] == "" {
			halt("--status 可以是 %s", strings.Join(sortedKeys(names), "、"))
		}
	}
	out, layer, q := []Task{}, a.num("layer"), strings.ToLower(a.raw("q"))
	for _, t := range d.tasks(status...) {
		if (!a.has("role") || t.Role == a.raw("role")) && (!a.has("dept") || d.roles[t.Role].Dept == a.raw("dept")) && (layer == nil || *layer == t.Layer) && strings.Contains(strings.ToLower(t.Title+t.Goal+t.Accept), q) {
			out = append(out, t)
		}
	}
	return or(strings.Join(d.lines(out), "\n"), "没有符合的任务")
}

func main() {
	double := len(os.Args) == 1 && clicked()
	defer func() {
		p := recover()
		if p == nil {
			return
		}
		code := 2
		switch e := p.(type) {
		case stop:
			fmt.Fprintln(os.Stderr, string(e))
		default:
			code = 1
			fmt.Fprintf(os.Stderr, "程序出错：%v\n%s", e, debug.Stack())
		}
		pause(double)
		os.Exit(code)
	}()
	if double {
		welcome()
		return
	}
	if home, root := locate(); home != "" && root != filepath.Dir(home) {
		RUN = `"` + filepath.ToSlash(filepath.Join(home, exeName())) + `"`
	}
	c, a := parse(os.Args[1:])
	if c.name == "init" {
		fmt.Println(install())
		return
	}
	d := open(a.who)
	defer d.db.Close()
	if out := c.call(d, a); out != "" {
		fmt.Println(out)
	}
	if out := d.news(); out != "" {
		fmt.Println(out)
	}
}

func pause(on bool) {
	if on {
		fmt.Print("\n按回车关闭")
		fmt.Scanln()
	}
}

// welcome 是双击打开时走的路：没装就问一句再装，装好就开看板。
func welcome() {
	home, _ := locate()
	cwd, err := os.Getwd()
	must(err)
	if home == "" {
		fmt.Printf("要把任务系统装进这个文件夹吗？\n  %s\n\n按回车安装，直接关掉窗口就取消。", cwd)
		if _, err := fmt.Scanln(); err != nil && err.Error() != "unexpected newline" {
			return
		}
		fmt.Println("\n" + install() + "\n")
	}
	conf := open("user")
	port := conf.conf.Port
	conf.db.Close()
	serve(port, true)
}
