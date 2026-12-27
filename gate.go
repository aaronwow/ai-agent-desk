package main

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

// 放行、排队的先后，和负责人欠着的整理。这三件事只写在提示词里都管不住，所以由程序拦。

// ---- 放行 ----
// 前置完成只说明“做得了”，放行说明“可以做”。定稿没签字时，挂在闸上的任务领不了。

type Gate struct {
	Name, Who, Why string
	Opened         bool
	At             float64
}

func (d *Desk) gates() (out []Gate) {
	for _, r := range d.rows("select * from gate order by at,name") {
		out = append(out, Gate{Name: r.str("name"), Who: r.str("who"), Why: r.str("why"), Opened: r.int("opened") == 1, At: r.num("at")})
	}
	return
}

// shutGates 是还没放行的那些。
func (d *Desk) shutGates() map[string]bool {
	out := map[string]bool{}
	for _, g := range d.gates() {
		if !g.Opened {
			out[g.Name] = true
		}
	}
	return out
}

func (d *Desk) behind(name string, status ...string) []Task {
	return slices.DeleteFunc(d.tasks(status...), func(t Task) bool { return t.Gate != name })
}

// newGate 建一道关着的闸，已经有的不动。
func (d *Desk) newGate(name string) {
	if len(d.rows("select 1 from gate where name=?", name)) == 0 {
		d.exec("insert into gate(name,opened,who,why,at) values(?,0,?,'',?)", name, d.who, now())
		d.log("gate", 0, map[string]any{"name": name, "do": "new"})
	}
}

func (d *Desk) checkGate(t Task) {
	if t.Gate != "" && d.shutGates()[t.Gate] {
		halt("T%d 要等“%s”放行，现在还没放行，粗样也先不做。定稿以后由负责人放行", t.Num, t.Gate)
	}
}

// gate 改一道闸：挂上或摘下任务，放行或关上。
func (d *Desk) gate(name string, add, drop []string, open, shut string) {
	d.chief("放行")
	name = need(name, "放行的名称，例如一张图或一个功能的名字", 2)
	if open != "" && shut != "" {
		halt("--open 和 --close 只能写一个")
	}
	if open != "" {
		d.debt()
	}
	d.write(func() {
		if len(add) == 0 && len(d.rows("select 1 from gate where name=?", name)) == 0 {
			halt("没有“%s”。先用 --add 挂上任务", name)
		}
		d.newGate(name)
		for _, k := range add {
			t := d.task(k)
			expect(t, movable...)
			d.put(t.Num, map[string]any{"gate": name})
			d.log("gate", t.Num, map[string]any{"name": name, "do": "add"})
		}
		for _, k := range drop {
			t := d.task(k)
			if t.Gate != name {
				halt("T%d 没挂在“%s”上", t.Num, name)
			}
			d.put(t.Num, map[string]any{"gate": ""})
			d.log("gate", t.Num, map[string]any{"name": name, "do": "drop"})
		}
		if open != "" || shut != "" {
			why, what := need(open+shut, "放行核对了什么、谁点的头，或关上的原因", 6), map[bool]string{true: "open", false: "close"}[open != ""]
			d.exec("update gate set opened=?,who=?,why=?,at=? where name=?", open != "", d.who, why, now(), name)
			d.log("gate", 0, map[string]any{"name": name, "do": what, "why": why})
		}
	})
}

func (d *Desk) gateLines(names ...string) (out []string) {
	for _, g := range d.gates() {
		if len(names) > 0 && !slices.Contains(names, g.Name) {
			continue
		}
		state := "还没放行"
		if g.Opened {
			state = "已放行"
		}
		line := fmt.Sprintf("  %s：%s", g.Name, state)
		if g.Why != "" {
			line += fmt.Sprintf("（%s %s，%s）", when(g.At), g.Who, g.Why)
		}
		out = append(out, line)
		if l := d.behind(g.Name, unfinished...); len(l) > 0 {
			out = append(out, "      挂着 "+ids(l))
		}
		if l := d.behind(g.Name, "running"); !g.Opened && len(l) > 0 {
			var who []string
			for _, t := range l {
				who = append(who, fmt.Sprintf("T%d 在 %s 手上", t.Num, t.Holder))
			}
			out = append(out, "      关上不会让正在做的自动停下。逐个叫停，看到交回、程序也停了才算："+strings.Join(who, "、"))
		}
	}
	return
}

// ---- 重操作的先后 ----

const freshTicket = 5 * time.Second

type Ticket struct {
	Path, Who string
	Rank      int
	At        string
}

func (d *Desk) queueDir() string { return filepath.Join(d.home, "data", "queue") }

// rank 是第几档。先认全名，再认岗位，没写到的排最后。
func (d *Desk) rank(who string) int {
	role, _, _ := strings.Cut(who, "/")
	for _, name := range []string{who, role} {
		for n, row := range d.conf.HeavyOrder {
			if slices.Contains(row, name) {
				return n
			}
		}
	}
	return len(d.conf.HeavyOrder)
}

// waiting 是在排队的，按档、再按先后。号牌由它的程序锁着，锁得上说明那个程序已经没了，顺手清掉。
func (d *Desk) waiting() []Ticket {
	out := []Ticket{}
	files, _ := filepath.Glob(filepath.Join(d.queueDir(), "*.ticket"))
	for _, path := range files {
		part := strings.SplitN(strings.TrimSuffix(filepath.Base(path), ".ticket"), "~", 3)
		f, err := os.OpenFile(path, os.O_RDWR, 0o644)
		if err != nil || len(part) != 3 {
			continue
		}
		info, err := f.Stat()
		dead := err == nil && time.Since(info.ModTime()) > freshTicket && tryLock(f)
		f.Close()
		if dead {
			os.Remove(path)
			continue
		}
		who, _ := url.PathUnescape(part[2])
		out = append(out, Ticket{Path: path, Who: who, Rank: d.rank(who), At: part[0]})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Rank != out[j].Rank {
			return out[i].Rank < out[j].Rank
		}
		return out[i].At < out[j].At
	})
	return out
}

// queueUp 让重操作排队：同一档先到先做，同时跑的个数到了上限就等。返回放开的办法和等了多久。
func (d *Desk) queueUp(op string) (func(), float64) {
	if !d.operations()[op].Heavy {
		return func() {}, 0
	}
	must(os.MkdirAll(d.queueDir(), 0o755))
	mine := filepath.Join(d.queueDir(), fmt.Sprintf("%020d~%d~%s.ticket", time.Now().UnixNano(), os.Getpid(), url.PathEscape(d.who)))
	ticket, err := os.OpenFile(mine, os.O_RDWR|os.O_CREATE, 0o644)
	must(err)
	if !tryLock(ticket) {
		halt("排队的号牌锁不上：%s", mine)
	}
	leave := func() { ticket.Close(); os.Remove(mine) }
	slots, start, said := max(d.conf.HeavySlots, 1), now(), ""
	for {
		ahead, busy := []string{}, []string{}
		for _, t := range d.waiting() {
			if t.Path == mine {
				break
			}
			ahead = append(ahead, t.Who)
		}
		for i := 0; i < slots; i++ {
			path := filepath.Join(d.home, "data", fmt.Sprintf("heavy-%d", i))
			f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644)
			must(err)
			// 前面的人比名额少，才轮到自己去占
			if len(ahead) < slots && tryLock(f) {
				f.Truncate(0)
				f.WriteAt([]byte(d.who+" 在跑 "+op+"，"+when(now())+" 开始"), 0)
				leave()
				waited := 0.0
				if said != "" {
					waited = now() - start
				}
				return func() { f.Close() }, waited
			}
			if !tryLock(f) {
				text, _ := os.ReadFile(path)
				busy = append(busy, string(text))
			}
			f.Close()
		}
		line := strings.Join(busy, "；")
		if len(ahead) > 0 {
			line = strings.Trim(line+"；前面还有 "+strings.Join(ahead, "、"), "；")
		}
		if line != said && line != "" {
			said = line
			fmt.Fprintf(os.Stderr, "[排队] %s。轮到后自动开始\n", line)
		}
		time.Sleep(time.Second)
	}
}

func (d *Desk) queueText() string {
	out := []string{}
	for i := 0; i < max(d.conf.HeavySlots, 1); i++ {
		path := filepath.Join(d.home, "data", fmt.Sprintf("heavy-%d", i))
		if f, err := os.OpenFile(path, os.O_RDWR, 0o644); err == nil {
			if !tryLock(f) {
				text, _ := os.ReadFile(path)
				out = append(out, "正在跑："+string(text))
			}
			f.Close()
		}
	}
	for n, t := range d.waiting() {
		out = append(out, fmt.Sprintf("%d. %s　第 %d 档", n+1, t.Who, t.Rank+1))
	}
	return or(strings.Join(out, "\n"), "没人在跑，也没人在排")
}

// ---- 欠着的整理 ----

// long 列出超过行数的补充规则。一行按 100 字折算，免得把几条挤成一行。
func (d *Desk) long(times int) (out []string) {
	limit := d.conf.NotesLines * times
	if limit <= 0 {
		return
	}
	files, _ := filepath.Glob(filepath.Join(d.home, "notes", "*.md"))
	for _, path := range files {
		data, err := os.ReadFile(path)
		must(err)
		n := 0
		for _, line := range strings.Split(string(trimBOM(data)), "\n") {
			if l := len([]rune(strings.TrimSpace(line))); l > 0 {
				n += (l + 99) / 100
			}
		}
		if n > limit {
			out = append(out, fmt.Sprintf("%s 约 %d 行，该收到 %d 行以内", d.rel(path), n, d.conf.NotesLines))
		}
	}
	return
}

// dues 是该整理的提醒，overdue 是拖到两倍的。
func (d *Desk) dues() (out []string) {
	if d.retroDue() {
		out = append(out, fmt.Sprintf("该复盘了：上次复盘后又完成 %d 项。运行 %s retro --as lead", d.sinceRetro(), RUN))
	}
	if l := d.long(1); len(l) > 0 {
		out = append(out, "补充规则太长，没人记得住，删掉过时的、合并重复的："+strings.Join(l, "；"))
	}
	return
}

// debt 在拖到两倍时拦住负责人派新活。答复、验收和用户自己的操作不受影响。
func (d *Desk) debt() {
	if d.role != "lead" {
		return
	}
	bad := d.long(2)
	if d.conf.RetroEvery > 0 && d.sinceRetro() >= 2*d.conf.RetroEvery {
		bad = append(bad, fmt.Sprintf("上次复盘后已完成 %d 项，先运行 %s retro --as lead", d.sinceRetro(), RUN))
	}
	if len(bad) > 0 {
		halt("先整理再派新活。答复和验收照常。\n  %s", strings.Join(bad, "\n  "))
	}
}
