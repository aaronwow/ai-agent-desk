package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// 任务流转。所有写入都经过这里，命令行和网页共用同一套规则。

const NONE = "无"

var names = map[string]string{"proposed": "待定", "todo": "待做", "running": "进行中", "review": "待验收", "done": "已完成", "blocked": "卡住", "paused": "暂停", "closed": "已关闭"}
var unfinished = []string{"proposed", "todo", "running", "review", "blocked", "paused"}
var movable = []string{"proposed", "todo", "blocked", "paused"}

type Task struct {
	Num, Layer, Prio, Merged                                               int
	Title, Goal, Accept, Role, Status, Holder, Place, Base, Result, Reason string
	Pinned, Created, Updated, Started, Finished, Spent                     float64
	Scope, Files                                                           []string
}

type Result struct {
	Did, Checked, Untested, Slow, OutsideWhy string
	Files, Outside, Shared                   []string
	Waived                                   []Hit
	Runs                                     []Ran
}

type Ran struct {
	Name    string
	Seconds float64
}

func toTask(r Row) Task {
	t := Task{Num: r.int("num"), Layer: r.int("layer"), Prio: r.int("prio"), Merged: r.int("merged"),
		Title: r.str("title"), Goal: r.str("goal"), Accept: r.str("accept"), Role: r.str("role"), Status: r.str("status"), Holder: r.str("holder"),
		Place: r.str("place"), Base: r.str("base"), Result: r.str("result"), Reason: r.str("reason"),
		Pinned: r.num("pinned"), Created: r.num("created"), Updated: r.num("updated"), Started: r.num("started"), Finished: r.num("finished"), Spent: r.num("spent")}
	must(json.Unmarshal([]byte(r.str("scope")), &t.Scope))
	must(json.Unmarshal([]byte(r.str("files")), &t.Files))
	return t
}

func (t Task) result() (r Result) {
	if t.Result != "" {
		must(json.Unmarshal([]byte(t.Result), &r))
	}
	return
}

func number(s, mark string) int {
	n, err := strconv.Atoi(strings.TrimPrefix(strings.ToUpper(strings.TrimSpace(s)), mark))
	if err != nil {
		halt("编号写成 %s12 这样，收到的是 %s", mark, s)
	}
	return n
}

func ids(list []Task) string {
	var out []string
	for _, t := range list {
		out = append(out, fmt.Sprintf("T%d %s", t.Num, t.Title))
	}
	return strings.Join(out, "、")
}

func tids(nums []int) string {
	var out []string
	for _, n := range nums {
		out = append(out, fmt.Sprintf("T%d", n))
	}
	return strings.Join(out, "、")
}

// ---- 读 ----

func (d *Desk) list(query string, args ...any) []Task {
	out := []Task{}
	for _, r := range d.rows(query, args...) {
		out = append(out, toTask(r))
	}
	return out
}

func (d *Desk) task(key string) Task { return d.get(number(key, "T")) }

func (d *Desk) get(num int) Task {
	l := d.list("select * from task where num=?", num)
	if len(l) == 0 {
		halt("没有任务 T%d", num)
	}
	return l[0]
}

func (d *Desk) tasks(status ...string) []Task {
	where, args := "", []any{}
	if len(status) > 0 {
		where = " where status in(?" + strings.Repeat(",?", len(status)-1) + ")"
		for _, s := range status {
			args = append(args, s)
		}
	}
	return d.list("select * from task"+where+" order by layer,prio,num", args...)
}

func (d *Desk) needs(num int) []Task {
	return d.list("select t.* from need n join task t on t.num=n.onto where n.task=? order by t.num", num)
}

func (d *Desk) unlocks(num int) []Task {
	return d.list("select t.* from need n join task t on t.num=n.task where n.onto=? and t.status not in('done','closed') order by t.num", num)
}

func (d *Desk) notes(num int) []Row {
	return d.rows("select * from note where task=? order by num", num)
}

func (d *Desk) asks(target string, task int) []Row {
	return d.rows("select * from ask where answered is null and (?='' or target=?) and (?=0 or task=?) order by num", target, target, task, task)
}

func (d *Desk) late(num int) (out []Task) {
	for _, n := range d.needs(num) {
		if n.Status != "done" {
			out = append(out, n)
		}
	}
	return
}

// clash 找出正在做的任务里，范围碰得到一起的。shared 里的文件大家都能改，不算。
func (d *Desk) clash(num int, scope []string) string {
	for _, t := range d.tasks("running") {
		if t.Num == num {
			continue
		}
		for _, a := range scope {
			for _, b := range t.Scope {
				if overlap(a, b) && !match(a, d.conf.Shared) && !match(b, d.conf.Shared) {
					return fmt.Sprintf("%s 和正在做的 T%d %s（%s，范围 %s）碰到一起", a, t.Num, t.Title, t.Holder, b)
				}
			}
		}
	}
	return ""
}

// queue 是前置都满足的待做任务，按该做的先后：插队、底层、优先级、能解开多少后续。
func (d *Desk) queue() []Task {
	out, weight := []Task{}, map[int]int{}
	for _, t := range d.tasks("todo") {
		if len(d.late(t.Num)) == 0 {
			out = append(out, t)
			weight[t.Num] = len(d.unlocks(t.Num))
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		switch {
		case a.Pinned != b.Pinned:
			return a.Pinned > b.Pinned
		case a.Layer != b.Layer:
			return a.Layer < b.Layer
		case a.Prio != b.Prio:
			return a.Prio < b.Prio
		case weight[a.Num] != weight[b.Num]:
			return weight[a.Num] > weight[b.Num]
		}
		return a.Num < b.Num
	})
	return out
}

// ready 把队列分成现在就能开的，和要等别人改完文件的。
func (d *Desk) ready() (open []Task, held map[int]string) {
	open, held = []Task{}, map[int]string{}
	for _, t := range d.queue() {
		if why := d.clash(t.Num, t.Scope); why != "" {
			held[t.Num] = why
		} else {
			open = append(open, t)
		}
	}
	return
}

func (d *Desk) full() bool {
	return d.conf.MaxRunning > 0 && len(d.tasks("running")) >= d.conf.MaxRunning
}

// ---- 写的公共部分 ----

func (d *Desk) log(action string, task int, detail map[string]any) {
	var t any
	if task > 0 {
		t = task
	}
	if detail == nil {
		detail = map[string]any{}
	}
	d.exec("insert into event(at,who,action,task,detail) values(?,?,?,?,?)", now(), d.who, action, t, compact(detail))
}

func (d *Desk) put(num int, set map[string]any) {
	set["updated"] = now()
	var cols []string
	var args []any
	for _, k := range sortedKeys(set) {
		v := set[k]
		if l, ok := v.([]string); ok {
			if l == nil {
				l = []string{}
			}
			v = compact(l)
		}
		cols, args = append(cols, k+"=?"), append(args, v)
	}
	d.exec("update task set "+strings.Join(cols, ",")+" where num=?", append(args, num)...)
}

func (d *Desk) say(num int, kind, body string) {
	d.exec("insert into note(task,at,who,kind,body) values(?,?,?,?,?)", num, now(), d.who, kind, body)
}

func (d *Desk) named() {
	if d.who == "" {
		halt("要写明身份，例如 --as lead")
	}
}

func (d *Desk) isChief() bool { return d.who == "user" || d.role == "lead" }

func (d *Desk) chief(what string) {
	d.named()
	if !d.isChief() {
		halt("%s由负责人决定。你可以运行 ask 提出来", what)
	}
}

func expect(t Task, status ...string) {
	if !slices.Contains(status, t.Status) {
		var want []string
		for _, s := range status {
			want = append(want, names[s])
		}
		halt("T%d 现在是“%s”，这一步要求是“%s”", t.Num, names[t.Status], strings.Join(want, "、"))
	}
}

func (d *Desk) holding(key string) Task {
	d.named()
	t := d.task(key)
	expect(t, "running")
	if t.Holder != d.who {
		halt("T%d 在 %s 手上，你是 %s", t.Num, t.Holder, d.who)
	}
	return t
}

func need(value, what string, least int) string {
	value = strings.TrimSpace(value)
	if n := len([]rune(value)); n == 0 {
		halt("要写清%s", what)
	} else if n < least {
		halt("要写清%s，现在只有“%s”", what, value)
	}
	return value
}

// ---- 任务本身 ----

type Item struct {
	Key    string   `json:"key"`
	Title  string   `json:"title"`
	Role   string   `json:"role"`
	Goal   string   `json:"goal"`
	Accept string   `json:"accept"`
	Layer  *int     `json:"layer"`
	Prio   *int     `json:"prio"`
	Needs  []string `json:"needs"`
	Scope  []string `json:"scope"`
	num    int
}

func between(layer, prio int) {
	if layer < 0 || layer > 9 || prio < 0 || prio > 3 {
		halt("层次是 0 至 9，0 最底层。优先级是 0 至 3，0 最急")
	}
}

func (d *Desk) insert(i Item, told bool) int {
	if i.Role == "" && len(d.roles) == 3 {
		i.Role = "worker"
	}
	if _, ok := d.roles[i.Role]; !ok {
		halt("“%s”没写清归哪个岗位（%s）", i.Title, i.Role)
	}
	layer, prio, status := 5, 2, "proposed"
	if i.Layer != nil {
		layer = *i.Layer
	}
	if i.Prio != nil {
		prio = *i.Prio
	}
	between(layer, prio)
	if d.isChief() || told {
		status = "todo"
	}
	if i.Scope == nil {
		i.Scope = []string{}
	}
	num := d.exec("insert into task(title,goal,accept,role,layer,prio,status,scope,created,updated) values(?,?,?,?,?,?,?,?,?,?)",
		need(i.Title, "标题", 2), strings.TrimSpace(i.Goal), strings.TrimSpace(i.Accept), i.Role, layer, prio, status, compact(i.Scope), now(), now())
	d.log("add", num, map[string]any{"title": i.Title, "role": i.Role, "status": status, "told": told})
	return num
}

// add 建一批任务。needs 可以写已有编号，也可以写同一批里的 key。told 表示用户在对话里直接交代的，不用负责人再采纳。
func (d *Desk) add(items []Item, told bool) []Task {
	d.named()
	keys := map[string]int{}
	d.write(func() {
		for i := range items {
			items[i].num = d.insert(items[i], told)
			if k := items[i].Key; k != "" {
				if keys[k] > 0 {
					halt("key 重复：%s", k)
				}
				keys[k] = items[i].num
			}
		}
		for _, i := range items {
			for _, n := range i.Needs {
				onto := keys[n]
				if onto == 0 {
					onto = number(n, "T")
				}
				d.link(i.num, onto)
			}
		}
	})
	out := []Task{}
	for _, i := range items {
		out = append(out, d.get(i.num))
	}
	return out
}

func (d *Desk) link(num, onto int) {
	d.get(onto)
	if num == onto || len(d.rows("with recursive up(n) as (select onto from need where task=? union select onto from need join up on task=n) select 1 from up where n=?", onto, num)) > 0 {
		halt("T%d 和 T%d 会互相等待", num, onto)
	}
	d.exec("insert or ignore into need values(?,?)", num, onto)
}

func (d *Desk) need(key string, add, drop []string) {
	d.chief("前置关系")
	d.write(func() {
		t := d.task(key)
		expect(t, movable...)
		for _, n := range add {
			d.link(t.Num, number(n, "T"))
		}
		for _, n := range drop {
			d.exec("delete from need where task=? and onto=?", t.Num, number(n, "T"))
		}
		d.log("need", t.Num, map[string]any{"add": add, "drop": drop})
	})
}

func (d *Desk) edit(key string, set map[string]any) {
	d.chief("改任务内容")
	if len(set) == 0 {
		halt("没有要改的内容")
	}
	d.write(func() {
		t := d.task(key)
		expect(t, movable...)
		if r, ok := set["role"].(string); ok && d.roles[r].ID == "" {
			halt("没有 %s 这个岗位", r)
		}
		if s, ok := set["title"].(string); ok {
			need(s, "标题", 2)
		}
		layer, prio := t.Layer, t.Prio
		if v, ok := set["layer"].(int); ok {
			layer = v
		}
		if v, ok := set["prio"].(int); ok {
			prio = v
		}
		between(layer, prio)
		detail := map[string]any{}
		for k, v := range set {
			detail[k] = v
		}
		d.put(t.Num, set)
		d.log("edit", t.Num, detail)
	})
}

func (d *Desk) move(key, what string, from []string, to, why, ask string) {
	d.chief(what)
	if ask != "" {
		why = need(why, ask, 2)
	}
	d.write(func() {
		t := d.task(key)
		expect(t, from...)
		if down := d.unlocks(t.Num); to == "closed" && len(down) > 0 {
			halt("还有任务在等它：%s。先改它们的前置，或用 merge", ids(down))
		}
		if t.Merged > 0 {
			halt("T%d 已并入 T%d，要重做请另建任务", t.Num, t.Merged)
		}
		d.put(t.Num, map[string]any{"status": to, "reason": why, "holder": "", "pinned": 0})
		if why != "" {
			d.say(t.Num, what, why)
		}
		d.log(to, t.Num, map[string]any{"was": t.Status, "why": why})
	})
}

func (d *Desk) approve(key string) { d.move(key, "采纳提议", []string{"proposed"}, "todo", "", "") }
func (d *Desk) pause(key, why string) {
	d.move(key, "暂停", []string{"proposed", "todo", "blocked"}, "paused", why, "暂停的原因")
}
func (d *Desk) resume(key, why string) {
	d.move(key, "恢复", []string{"paused", "blocked"}, "todo", why, "可以恢复的理由")
}
func (d *Desk) shut(key, why string) {
	d.move(key, "关闭", movable, "closed", why, "关闭的原因")
}
func (d *Desk) reopen(key, why string) {
	d.move(key, "重新打开", []string{"closed", "done"}, "todo", why, "重新打开的原因")
}

func (d *Desk) pick(key, why string) {
	d.chief("插队")
	why = need(why, "先做它的理由", 2)
	d.write(func() {
		t := d.task(key)
		expect(t, "todo")
		if late := d.late(t.Num); len(late) > 0 {
			halt("前置还没完成：%s", ids(late))
		}
		d.put(t.Num, map[string]any{"pinned": now()})
		d.say(t.Num, "插队", why)
		d.log("pick", t.Num, map[string]any{"why": why})
	})
}

// merge 把 others 并进 key：验收条件相加，前置和下游都改到 key。
func (d *Desk) merge(key string, others []string, why string) {
	d.chief("合并")
	why = need(why, "合并的理由", 2)
	d.write(func() {
		t := d.task(key)
		expect(t, movable...)
		goal, accept, scope, nums := t.Goal, t.Accept, t.Scope, []int{}
		for _, k := range others {
			o := d.task(k)
			expect(o, movable...)
			if o.Num == t.Num {
				halt("不能并入自己")
			}
			if o.Role != t.Role {
				halt("T%d 归 %s，T%d 归 %s。一项任务只归一个岗位，不能合并", o.Num, o.Role, t.Num, t.Role)
			}
			goal += fmt.Sprintf("\n\n并入 T%d %s\n%s", o.Num, o.Title, o.Goal)
			accept += "\n" + o.Accept
			for _, s := range o.Scope {
				if !slices.Contains(scope, s) {
					scope = append(scope, s)
				}
			}
			up, down := d.needs(o.Num), d.rows("select task from need where onto=?", o.Num)
			d.exec("delete from need where task=? or onto=?", o.Num, o.Num)
			for _, n := range up {
				if n.Num != t.Num {
					d.link(t.Num, n.Num)
				}
			}
			for _, r := range down {
				if n := r.int("task"); n != t.Num {
					d.link(n, t.Num)
				}
			}
			d.put(o.Num, map[string]any{"status": "closed", "merged": t.Num, "reason": why})
			d.say(o.Num, "合并", fmt.Sprintf("并入 T%d。%s", t.Num, why))
			d.log("merged", o.Num, map[string]any{"into": t.Num, "why": why})
			nums = append(nums, o.Num)
		}
		if len(nums) == 0 {
			halt("写明要并进来的其他任务")
		}
		d.put(t.Num, map[string]any{"goal": strings.TrimSpace(goal), "accept": strings.TrimSpace(accept), "scope": scope})
		d.say(t.Num, "合并", "并入 "+tids(nums)+"。"+why)
		d.log("merge", t.Num, map[string]any{"rest": nums, "why": why})
	})
}

// split 拆成几项。原项保留总验收，等子项都完成后再做。
func (d *Desk) split(key string, items []Item, why string) []Task {
	d.chief("拆分")
	why = need(why, "拆分的理由", 2)
	if len(items) < 2 {
		halt("至少拆成两项")
	}
	made := []int{}
	d.write(func() {
		t := d.task(key)
		expect(t, movable...)
		up := d.needs(t.Num)
		for _, i := range items {
			if i.Role == "" {
				i.Role = t.Role
			}
			if i.Layer == nil {
				i.Layer = &t.Layer
			}
			if i.Prio == nil {
				i.Prio = &t.Prio
			}
			num := d.insert(i, false)
			for _, n := range up {
				d.link(num, n.Num)
			}
			made = append(made, num)
		}
		for _, n := range made {
			d.link(t.Num, n)
		}
		d.say(t.Num, "拆分", "拆成 "+tids(made)+"。"+why)
		d.log("split", t.Num, map[string]any{"made": made, "why": why})
	})
	out := []Task{}
	for _, n := range made {
		out = append(out, d.get(n))
	}
	return out
}

// ---- 做 ----

func (d *Desk) take(key string, extra []string) Task {
	d.named()
	if d.who == "user" {
		halt("领取由岗位来做")
	}
	base := d.snapshot() // 大仓库里要几秒，放在写入锁外面
	num := 0
	d.write(func() {
		for _, t := range d.tasks("running") {
			if t.Holder == d.who {
				halt("你手上还有 T%d %s，先交付或交回。同一岗位要另开一个对话时，用 %s/2 这样的名字", t.Num, t.Title, d.role)
			}
		}
		if d.full() {
			halt("已经有 %d 项在做，到了设定的上限。等一项交付再领", d.conf.MaxRunning)
		}
		var t Task
		if key != "" {
			t = d.task(key)
			expect(t, "todo")
			if late := d.late(t.Num); len(late) > 0 {
				halt("前置还没完成：%s", ids(late))
			}
			if t.Role != d.role {
				halt("T%d %s 归 %s（%s），你是 %s。各岗位只做自己的任务", t.Num, t.Title, d.roles[t.Role].Name, t.Role, d.who)
			}
		} else {
			open, _ := d.ready()
			for _, o := range open {
				if o.Role == d.role {
					t = o
					break
				}
			}
			if t.Num == 0 {
				halt("现在没有轮到 %s 的任务", d.role)
			}
		}
		if t.Accept == "" {
			halt("T%d 没写怎么算完成，请负责人先用 edit 补 --accept", t.Num)
		}
		scope := t.Scope
		for _, s := range extra {
			if !slices.Contains(scope, s) {
				scope = append(scope, s)
			}
		}
		if len(scope) == 0 {
			halt("T%d 还没定要改哪些文件。加 --scope 写文件或文件夹，只查不改就写 --scope 无", t.Num)
		}
		if why := d.clash(t.Num, scope); why != "" {
			halt("%s。换一项，或等它交付", why)
		}
		set := map[string]any{"status": "running", "holder": d.who, "place": d.root, "started": now(), "finished": nil, "base": "", "reason": "", "pinned": 0, "scope": scope}
		if base != nil {
			set["base"] = compact(base)
		}
		d.put(t.Num, set)
		d.log("take", t.Num, map[string]any{"why": t.Reason})
		num = t.Num
	})
	return d.get(num)
}

// touched 是这项任务到目前为止改过的文件，包括中途停下之前的。不在 git 里时第二个值是 false。
func (d *Desk) touched(t Task) ([]string, bool) {
	fresh, ok := d.since(t.Base)
	if !ok {
		return t.Files, false
	}
	for _, f := range t.Files {
		if !slices.Contains(fresh, f) {
			fresh = append(fresh, f)
		}
	}
	sort.Strings(fresh)
	return fresh, true
}

// divide 把改过的文件分成自己的、范围外的，和没写进范围的公用文件。同一时间别的任务范围里的不算在内。
func (d *Desk) divide(t Task, files []string) (own, extra, shared []string) {
	var others []string
	for _, o := range d.list("select * from task where num<>? and started is not null and (status='running' or updated>=?)", t.Num, t.Started) {
		if o.Place == t.Place {
			others = append(others, o.Scope...)
		}
	}
	for _, f := range files {
		switch {
		case match(f, t.Scope) || slices.Contains(t.Files, f):
			own = append(own, f)
		case match(f, others):
		case match(f, d.conf.Shared):
			shared = append(shared, f)
		default:
			extra = append(extra, f)
		}
	}
	return
}

func (d *Desk) note(key, body string) {
	body = need(body, "进展", 2)
	d.write(func() {
		t := d.holding(key)
		d.say(t.Num, "进展", body)
		d.put(t.Num, map[string]any{})
		d.log("note", t.Num, nil)
	})
}

func (d *Desk) scope(key string, add, drop []string, why string) []string {
	var out []string
	d.write(func() {
		t := d.task(key)
		if !d.isChief() {
			d.holding(key)
		}
		if len(add) > 0 && t.Status == "running" {
			need(why, "为什么要扩大范围", 2)
			if c := d.clash(t.Num, add); c != "" {
				halt("%s。等它交付，或请负责人安排", c)
			}
		}
		for _, s := range append(slices.Clone(t.Scope), add...) {
			if !slices.Contains(drop, s) && !slices.Contains(out, s) {
				out = append(out, s)
			}
		}
		d.put(t.Num, map[string]any{"scope": out})
		if why != "" {
			d.say(t.Num, "范围", strings.Join(add, "、")+" "+why)
		}
		d.log("scope", t.Num, map[string]any{"add": add, "drop": drop, "why": why})
	})
	return out
}

func (d *Desk) here(t Task) {
	if t.Place != d.root {
		halt("这项任务是在 %s 领的，回到那里再运行，否则算不清改了哪些文件", t.Place)
	}
}

// halfway 是交回待做（handoff）或标为卡住（block）。改过的文件记在任务上，接手时能看到。
func (d *Desk) halfway(key, kind, why, then string) {
	t := d.holding(key)
	d.here(t)
	what, status, label := "接手后第一步", "todo", "交接"
	if kind == "block" {
		what, status, label = "什么条件下可以恢复", "blocked", "卡住"
	}
	why, then = need(why, "停在哪、为什么", 2), need(then, what, 2)
	files, _ := d.touched(t)
	files, _, _ = d.divide(t, files)
	d.write(func() {
		d.put(t.Num, map[string]any{"status": status, "holder": "", "base": "", "reason": then, "files": files, "spent": t.Spent + now() - t.Started})
		d.say(t.Num, label, why+"\n下一步："+then)
		d.log(kind, t.Num, map[string]any{"files": files})
	})
}

func (d *Desk) finish(key string, r Result, listed []string) Result {
	t := d.holding(key)
	d.here(t)
	r.Did, r.Checked = need(r.Did, "做了什么", 2), need(r.Checked, "核对了什么、结果如何", 2)
	r.Untested, r.Slow = need(r.Untested, "哪些没测，都测了就写“无”", 1), need(r.Slow, "慢在哪、卡在哪、建议怎么改，没有就写“无”", 1)
	files, ok := d.touched(t)
	if !ok {
		if len(listed) == 0 {
			halt("这里没有 git 基线，要用 --files 列出改过的文件，没改文件就写 --files 无")
		}
		files = append(files, slices.DeleteFunc(listed, func(s string) bool { return s == NONE })...)
	}
	r.Files, r.Outside, r.Shared = d.divide(t, files)
	if len(r.Outside) > 0 && strings.TrimSpace(r.OutsideWhy) == "" {
		show := r.Outside[:min(len(r.Outside), 20)]
		halt("这些改动不在任务范围内，共 %d 个：\n  %s\n本来就该改的，用 scope 加进来并写理由。别的岗位的事要撤回，另提任务。不是你改的，用 --outside 写明", len(r.Outside), strings.Join(show, "\n  "))
	}
	bad, waived := d.lint(append(slices.Clone(r.Files), r.Outside...))
	if len(bad) > 0 {
		halt("写法检查没通过：\n%s\n改掉再交付。确实要例外就在那一行写 %s-ok: 原因", report(bad), bad[0].Tag)
	}
	r.Waived, r.Runs = waived, d.checks(t.Num, r.Files)
	d.write(func() {
		d.put(t.Num, map[string]any{"status": "review", "finished": now(), "base": "", "files": r.Files, "result": compact(r), "spent": t.Spent + now() - t.Started})
		d.say(t.Num, "交付", fmt.Sprintf("做了什么：%s\n核对：%s\n没测：%s\n慢在哪：%s", r.Did, r.Checked, r.Untested, r.Slow))
		d.log("finish", t.Num, map[string]any{"files": len(r.Files), "waived": len(waived)})
	})
	return r
}

func (d *Desk) checks(num int, files []string) []Ran {
	out := []Ran{}
	for _, c := range d.conf.Checks {
		if !slices.ContainsFunc(files, func(f string) bool { return match(f, c.When) }) {
			continue
		}
		if c.Minutes <= 0 {
			c.Minutes = 10
		}
		free, waited := d.queueUp("检查/" + c.Name)
		cmd, text, start := shell(c.Cmd), bytes.Buffer{}, now()
		cmd.Dir, cmd.Stdout, cmd.Stderr = d.root, &text, &text
		cmd.WaitDelay = 5 * time.Second
		must(cmd.Start())
		late := false
		timer := time.AfterFunc(time.Duration(c.Minutes)*time.Minute, func() { late = true; killTree(cmd) })
		err := cmd.Wait()
		timer.Stop()
		free()
		took := now() - start
		d.clock("检查/"+c.Name, took, waited, err == nil, num, c.Cmd, "")
		if late {
			halt("检查“%s”超过 %d 分钟，已停止", c.Name, c.Minutes)
		}
		if err != nil {
			tail := []rune(strings.ToValidUTF8(text.String(), "?"))
			halt("检查“%s”没通过（%s）：\n%s", c.Name, c.Cmd, strings.TrimSpace(string(tail[max(0, len(tail)-1500):])))
		}
		out = append(out, Ran{c.Name, took})
	}
	return out
}

func (d *Desk) verdict(key string, pass bool, body string) {
	d.named()
	what := "哪条不成立、要改成什么样"
	if pass {
		what = "核对了哪些条件、怎么核对的"
	}
	body = need(body, what, 6)
	d.write(func() {
		t := d.task(key)
		expect(t, "review")
		if d.who == t.Holder {
			halt("不能验收自己的交付")
		}
		if d.who != "user" && !d.roles[d.role].Review {
			halt("%s 没有验收权限，由负责人、验收者或用户验收", d.who)
		}
		if pass {
			d.put(t.Num, map[string]any{"status": "done", "reason": ""})
			d.say(t.Num, "验收通过", body)
			d.log("accept", t.Num, nil)
		} else {
			d.put(t.Num, map[string]any{"status": "todo", "pinned": now(), "reason": body})
			d.say(t.Num, "退回", body)
			d.log("return", t.Num, nil)
		}
	})
}

// ---- 提问与经验 ----

func (d *Desk) ask(question, why string, options []string, task string, user bool) int {
	d.named()
	if user && d.role != "lead" {
		halt("只有负责人能问用户。去掉 --user，问题会交给负责人")
	}
	target, num := "lead", 0
	if user {
		target = "user"
	}
	if options == nil {
		options = []string{}
	}
	d.write(func() {
		var t any
		if task != "" {
			t = d.task(task).Num
		}
		num = d.exec("insert into ask(task,at,who,target,question,why,options) values(?,?,?,?,?,?,?)", t, now(), d.who, target, need(question, "问题", 2), why, compact(options))
		n, _ := t.(int)
		d.log("ask", n, map[string]any{"ask": num})
	})
	return num
}

func (d *Desk) oneAsk(key string) Row {
	l := d.rows("select * from ask where num=?", number(key, "Q"))
	if len(l) == 0 {
		halt("没有提问 %s", key)
	}
	if l[0]["answered"] != nil {
		halt("Q%d 已经答复过：%s", l[0].int("num"), l[0].str("answer"))
	}
	return l[0]
}

// answer 的 quoted 表示负责人转记用户在对话里的原话。
func (d *Desk) answer(key, body string, quoted bool) {
	d.chief("答复")
	body = need(body, "答复", 1)
	d.write(func() {
		q, by, name := d.oneAsk(key), d.who, "负责人"
		if d.who == "user" || quoted {
			by, name = "user", "用户"
		}
		if q.str("target") == "user" && by != "user" {
			halt("Q%d 要用户本人答复。用户已经在对话里说了，就加 --from-user 并记原话", q.int("num"))
		}
		d.exec("update ask set answer=?,by=?,answered=? where num=?", body, by, now(), q.int("num"))
		if n := q.int("task"); n > 0 {
			d.say(n, "答复", fmt.Sprintf("Q%d %s\n%s：%s", q.int("num"), q.str("question"), name, body))
		}
		d.log("answer", q.int("task"), map[string]any{"ask": q.int("num"), "by": by})
	})
}

func (d *Desk) escalate(key, why string) {
	d.chief("转给用户")
	why = need(why, "为什么必须用户决定、不决定的后果", 2)
	d.write(func() {
		q := d.oneAsk(key)
		d.exec("update ask set target='user',why=? where num=?", why, q.int("num"))
		d.log("escalate", q.int("task"), map[string]any{"ask": q.int("num")})
	})
}

func (d *Desk) learn(key, title, body, bounds, evidence, level, task string) {
	d.named()
	if level == "" {
		level = "confirmed"
	}
	if !slices.Contains([]string{"confirmed", "lead", "withdrawn"}, level) {
		halt("--level 是 confirmed（已核实）、lead（线索）或 withdrawn（撤回）")
	}
	if level == "confirmed" && strings.TrimSpace(evidence) == "" {
		halt("已核实的经验要写 --evidence。还没核实就用 --level lead")
	}
	d.write(func() {
		var t any
		if task != "" {
			t = d.task(task).Num
		}
		d.exec("insert into fact(key,title,body,bounds,evidence,level,who,task,at) values(?,?,?,?,?,?,?,?,?)",
			strings.ToLower(strings.Trim(need(key, "关键词", 2), "/")), need(title, "标题", 2), need(body, "内容", 2), bounds, evidence, level, d.who, t, now())
		d.log("learn", 0, map[string]any{"key": key})
	})
}

// recall 每个关键词只取最新一条，撤回的不列。
func (d *Desk) recall(query string) []Row {
	out := []Row{}
	for _, r := range d.rows("select * from fact where num in(select max(num) from fact group by key) and level<>'withdrawn' order by num desc") {
		text, hit := strings.ToLower(r.str("key")+" "+r.str("title")+" "+r.str("body")+" "+r.str("bounds")), true
		for _, w := range strings.Fields(strings.ToLower(query)) {
			hit = hit && strings.Contains(text, w)
		}
		if hit {
			out = append(out, r)
		}
	}
	return out
}
