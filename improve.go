package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// 计时、重操作排队、复盘和改进。

func (d *Desk) clock(op string, seconds, waited float64, ok bool, task int, cmd, remark string) {
	var t any
	if task > 0 {
		t = task
	}
	d.write(func() {
		d.exec("insert into run(at,who,task,op,cmd,seconds,waited,ok,remark) values(?,?,?,?,?,?,?,?,?)", now(), d.who, t, op, shorten(cmd, 500), seconds, waited, ok, remark)
	})
}

// known 要求操作名统一，才能前后比较。
func (d *Desk) known(op, fresh string) {
	set := map[string]bool{}
	for id := range d.operations() {
		set[id] = true
	}
	for _, r := range d.rows("select distinct op from run") {
		set[r.str("op")] = true
	}
	if !set[op] && fresh == "" {
		have := strings.Join(sortedKeys(set), "、")
		if have == "" {
			have = NONE
		}
		halt("没有“%s”这个操作名。已有：%s。确实是新的就加 --new 说明", op, have)
	}
}

// queueUp 让重操作排队：同时跑的个数到了上限就等。返回放开的办法和等了多久。
func (d *Desk) queueUp(op string) (func(), float64) {
	if !d.operations()[op].Heavy {
		return func() {}, 0
	}
	start, told := now(), false
	for {
		var busy []string
		for i := 0; i < max(d.conf.HeavySlots, 1); i++ {
			path := filepath.Join(d.home, "data", fmt.Sprintf("heavy-%d", i))
			f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644)
			must(err)
			if tryLock(f) {
				f.Truncate(0)
				f.WriteAt([]byte(d.who+" 在跑 "+op+"，"+when(now())+" 开始"), 0)
				waited := 0.0
				if told {
					waited = now() - start
				}
				return func() { f.Close() }, waited
			}
			text, _ := os.ReadFile(path)
			busy = append(busy, string(text))
			f.Close()
		}
		if !told {
			told = true
			fmt.Fprintf(os.Stderr, "[排队] %s。轮到后自动开始\n", strings.Join(busy, "；"))
		}
		time.Sleep(time.Second)
	}
}

func (d *Desk) current() int {
	for _, t := range d.tasks("running") {
		if t.Holder == d.who {
			return t.Num
		}
	}
	return 0
}

func middle(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	sort.Float64s(v)
	return v[len(v)/2]
}

func (d *Desk) recent(op string, from float64, last int) (out []float64) {
	for _, r := range d.rows("select seconds from run where op=? and ok=1 and at>=? order by num desc limit ?", op, from, last) {
		out = append(out, r.num("seconds"))
	}
	return
}

// slower 在最近一次成功的比平时慢一半以上，而且多出半分钟以上时，返回这次和平时的用时。
func (d *Desk) slower(op string) (last, usual float64, ok bool) {
	l := d.recent(op, 0, 11)
	if len(l) < 4 {
		return
	}
	last, usual = l[0], middle(l[1:])
	return last, usual, last > usual*1.5 && last-usual > 30
}

func (d *Desk) ops(from float64) []Row {
	table := d.operations()
	out := d.rows("select op,count(*) n,sum(seconds) total,sum(waited) waited,sum(case when ok=0 then seconds else 0 end) lost,sum(1-ok) failed from run where at>=? group by op order by total desc", from)
	for _, r := range out {
		op := r.str("op")
		r["median"], r["limit"], r["title"] = middle(d.recent(op, 0, 10)), d.conf.Limits[op], op
		if t := table[op].Title; t != "" {
			r["title"] = t
		}
		if last, _, ok := d.slower(op); ok {
			r["slower"] = last
		}
	}
	return out
}

type Times struct {
	Wait     float64 `json:"wait"`
	Work     float64 `json:"work"`
	Review   float64 `json:"review"`
	Stopped  float64 `json:"stopped"`
	Machine  float64 `json:"machine"`
	Queue    float64 `json:"queue"`
	Returned int     `json:"returned"`
}

// times 是一项任务的时间去向，单位秒。
func (d *Desk) times(num int) (x Times) {
	to := map[string]*float64{"add": &x.Wait, "take": &x.Work, "finish": &x.Review, "return": &x.Wait, "handoff": &x.Wait, "todo": &x.Wait, "block": &x.Stopped, "paused": &x.Stopped, "accept": nil, "closed": nil, "merged": nil}
	var at float64
	var where *float64
	for _, e := range append(d.rows("select at,action from event where task=? order by num", num), Row{"at": now(), "action": "add"}) {
		next, ok := to[e.str("action")]
		if !ok {
			continue
		}
		if where != nil {
			*where += e.num("at") - at
		}
		if e.str("action") == "return" {
			x.Returned++
		}
		at, where = e.num("at"), next
	}
	r := d.rows("select coalesce(sum(seconds),0) s,coalesce(sum(waited),0) w from run where task=?", num)[0]
	x.Machine, x.Queue = r.num("s"), r.num("w")
	return
}

func (d *Desk) lastRetro() float64 {
	return d.rows("select coalesce(max(at),0) at from event where action='retro'")[0].num("at")
}

func (d *Desk) sinceRetro() int {
	return d.rows("select count(distinct task) n from event where action='accept' and at>?", d.lastRetro())[0].int("n")
}

func (d *Desk) retroDue() bool { return d.conf.RetroEvery > 0 && d.sinceRetro() >= d.conf.RetroEvery }

func (d *Desk) retro(body string) {
	d.chief("复盘")
	body = need(body, "复盘结论：时间主要花在哪、改什么、提示词改了哪条", 6)
	d.write(func() { d.log("retro", 0, map[string]any{"text": body}) })
}

func (d *Desk) improves(all bool) []Row {
	if all {
		return d.rows("select * from improve order by num desc")
	}
	return d.rows("select * from improve where status in('proposed','trying') order by num desc")
}

func (d *Desk) oneImprove(key string, status ...string) Row {
	for _, r := range d.rows("select * from improve where num=?", number(key, "I")) {
		for _, s := range status {
			if r.str("status") == s {
				return r
			}
		}
	}
	halt("没有处在这一步的改进 %s", key)
	return nil
}

// suggest 谁都能提，由负责人决定试不试。
func (d *Desk) suggest(title, kind, op string) (num int) {
	d.named()
	if kind == "" {
		kind = "flow"
	}
	if kind != "flow" && kind != "tool" && kind != "prompt" {
		halt("--kind 是 flow（流程）、tool（工具）或 prompt（提示词）")
	}
	if op != "" {
		d.known(op, "")
	}
	title = need(title, "哪里慢或哪里不对，建议怎么改", 6)
	d.write(func() {
		num = d.exec("insert into improve(at,who,kind,title,op,status) values(?,?,?,?,?,'proposed')", now(), d.who, kind, title, op)
		d.log("suggest", 0, map[string]any{"improve": num})
	})
	return
}

// attempt 开始试行。记下改之前的耗时，之后用同一个操作名比较。
func (d *Desk) attempt(key string) {
	d.chief("试行改进")
	i := d.oneImprove(key, "proposed")
	var before any
	if op := i.str("op"); op != "" {
		l := d.recent(op, 0, 10)
		if len(l) == 0 {
			halt("“%s”还没有成功的计时，先量一次再改，否则没法比较", op)
		}
		before = middle(l)
	}
	d.write(func() {
		d.exec("update improve set status='trying',before=?,started=? where num=?", before, now(), i.int("num"))
		d.log("try", 0, map[string]any{"improve": i.int("num")})
	})
}

func (d *Desk) settle(key string, keep bool, why string) Row {
	d.chief("改进的去留")
	i, op := d.oneImprove(key, "proposed", "trying"), ""
	why, op = need(why, "结果和理由", 2), i.str("op")
	var after any
	n := 0
	if op != "" && i["started"] != nil {
		if l := d.recent(op, i.num("started"), 10); len(l) > 0 {
			after, n = middle(l), len(l)
		}
	}
	status := "dropped"
	if keep {
		status = "kept"
		if i.str("status") != "trying" {
			halt("先用 try 开始试行，再决定采用")
		}
		if op != "" && n == 0 {
			halt("改了之后“%s”还没跑过，没有结果可比", op)
		}
		if op != "" && after.(float64) >= i.num("before") {
			halt("没有变快：改前 %s，改后 %s。用 --drop 退回，或换个办法", span(i.num("before")), span(after.(float64)))
		}
	}
	d.write(func() {
		d.exec("update improve set status=?,after=?,ended=?,result=? where num=?", status, after, now(), why, i.int("num"))
		d.log("settle", 0, map[string]any{"improve": i.int("num"), "keep": keep})
	})
	i["after"], i["count"] = after, int64(n)
	return i
}

type Stats struct {
	Done   int      `json:"done"`
	Left   int      `json:"left"`
	PerDay *float64 `json:"per_day"`
	Days   *float64 `json:"days"`
}

// stats 按最近两周验收的任务算速度。少于 5 项就不推算。
func (d *Desk) stats() Stats {
	s := Stats{Done: len(d.tasks("done")), Left: len(d.tasks("todo", "running", "review", "blocked"))}
	r := d.rows("select count(distinct e.task) n,min(e.at) at from event e join task t on t.num=e.task where e.action='accept' and t.status='done' and e.at>?", now()-14*86400)[0]
	if n := r.num("n"); n >= 5 {
		per := n / max((now()-r.num("at"))/86400, 1)
		days := float64(s.Left) / per
		s.PerDay, s.Days = &per, &days
	}
	return s
}
