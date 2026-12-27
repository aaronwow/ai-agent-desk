package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// 看板。只在本机打开，身份是用户本人，所有写入走与命令行相同的规则。

func (d *Desk) state() Row {
	tasks := d.rows("select num,title,goal,accept,role,layer,prio,pinned,status,holder,reason,merged,started,updated,gate from task order by layer,prio,num")
	done, needs := map[int]bool{}, map[int][]int{}
	for _, t := range tasks {
		done[t.int("num")] = t.str("status") == "done"
	}
	for _, r := range d.rows("select task,onto from need order by onto") {
		needs[r.int("task")] = append(needs[r.int("task")], r.int("onto"))
	}
	open, held := d.ready()
	locked := d.shutGates()
	for _, t := range tasks {
		n, waits := t.int("num"), []int{}
		for _, o := range needs[n] {
			if !done[o] {
				waits = append(waits, o)
			}
		}
		t["waits"], t["held"], t["locked"] = waits, held[n], locked[t.str("gate")]
	}
	facts := []Row{}
	for _, f := range d.facts(false) {
		facts = append(facts, f.row())
	}
	roles, ready, skills := []Role{}, []int{}, []Row{}
	for _, id := range d.order {
		roles = append(roles, d.roles[id])
	}
	for _, t := range open {
		ready = append(ready, t.Num)
	}
	for _, s := range d.skills {
		skills = append(skills, Row{"name": s.Name, "about": s.About, "path": d.rel(s.Dir)})
	}
	return Row{"project": filepath.Base(filepath.Dir(d.home)), "names": names, "layers": d.layers(), "roles": roles, "departments": append([]Dept{}, d.departments()...), "skills": skills,
		"tasks": tasks, "ready": ready, "asks": d.asks("", 0), "facts": facts, "stats": d.stats(), "ops": d.ops(0), "improves": d.improves(true),
		"retro": Row{"since": d.sinceRetro(), "every": d.conf.RetroEvery, "due": d.retroDue()}}
}

func (d *Desk) detail(key string) Row {
	t := d.task(key)
	pick := func(list []Task) []int {
		out := []int{}
		for _, x := range list {
			out = append(out, x.Num)
		}
		return out
	}
	return Row{"notes": d.notes(t.Num), "times": d.times(t.Num), "needs": pick(d.needs(t.Num)), "unlocks": pick(d.unlocks(t.Num)), "scope": t.Scope, "message": d.message(t)}
}

// Act 是网页发来的一步操作。
type Act struct {
	Item
	Do, ID, Text, Kind string
	Others             []string
	Pass               bool
}

// 网页能做的事。领取、交付和计时属于岗位，不在网页里做。
func (d *Desk) act(a Act) {
	switch a.Do {
	case "add":
		d.add([]Item{a.Item}, false)
	case "edit":
		d.edit(a.ID, map[string]any{"title": a.Title, "role": a.Role, "goal": a.Goal, "accept": a.Accept, "layer": *a.Layer, "prio": *a.Prio})
	case "approve":
		d.approve(a.ID)
	case "pick":
		d.pick(a.ID, a.Text)
	case "pause":
		d.pause(a.ID, a.Text)
	case "resume":
		d.resume(a.ID, a.Text)
	case "close":
		d.shut(a.ID, a.Text)
	case "reopen":
		d.reopen(a.ID, a.Text)
	case "merge":
		d.merge(a.ID, a.Others, a.Text)
	case "verdict":
		d.verdict(a.ID, a.Pass, a.Text)
	case "answer":
		d.answer(a.ID, a.Text, false)
	case "suggest":
		d.suggest(a.Text, a.Kind, "")
	default:
		halt("网页不能做这一步")
	}
}

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	io.WriteString(w, compact(v))
}

// work 每次请求单独打开一次，设置和 skill 改了马上生效。
func work(w http.ResponseWriter, call func(d *Desk) any) {
	defer func() {
		if p := recover(); p != nil {
			if s, ok := p.(stop); ok {
				reply(w, 400, Row{"error": string(s)})
			} else {
				reply(w, 500, Row{"error": fmt.Sprint("程序出错：", p)})
			}
		}
	}()
	d := open("user")
	defer d.db.Close()
	reply(w, 200, call(d))
}

func handler(port int) http.Handler {
	hosts := []string{fmt.Sprintf("127.0.0.1:%d", port), fmt.Sprintf("localhost:%d", port)}
	mux := http.NewServeMux()
	for path, name := range map[string]string{"/{$}": "index.html", "/app.js": "app.js", "/style.css": "style.css"} {
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) { http.ServeFileFS(w, r, assets, "assets/web/"+name) })
	}
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) { work(w, func(d *Desk) any { return d.state() }) })
	mux.HandleFunc("GET /api/home", func(w http.ResponseWriter, r *http.Request) {
		work(w, func(d *Desk) any { return Row{"home": d.home} })
	})
	mux.HandleFunc("GET /api/task", func(w http.ResponseWriter, r *http.Request) {
		work(w, func(d *Desk) any { return d.detail(r.URL.Query().Get("num")) })
	})
	mux.HandleFunc("POST /api/do", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Desk") != "1" {
			reply(w, 403, Row{"error": "不接受这个请求"})
			return
		}
		work(w, func(d *Desk) any {
			var a Act
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1_000_000)).Decode(&a); err != nil {
				halt("参数不对：%v", err)
			}
			if a.Do == "edit" && (a.Layer == nil || a.Prio == nil) {
				halt("参数不全")
			}
			d.act(a)
			return Row{"ok": true}
		})
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'")
		// 挡住别的网站借用户的浏览器来访问本机看板
		origin := r.Header.Get("Origin")
		if !slices.Contains(hosts, r.Host) || origin != "" && !slices.Contains(hosts, strings.TrimPrefix(origin, "http://")) {
			reply(w, 403, Row{"error": "只能在本机打开"})
			return
		}
		mux.ServeHTTP(w, r)
	})
}

// mine 判断占着端口的是不是这个项目自己的看板。
func mine(url, home string) bool {
	r, err := (&http.Client{Timeout: 3 * time.Second}).Get(url + "/api/home")
	if err != nil {
		return false
	}
	defer r.Body.Close()
	var got struct{ Home string }
	return json.NewDecoder(r.Body).Decode(&got) == nil && got.Home == home
}

func serve(port int, show bool) {
	url := fmt.Sprintf("http://127.0.0.1:%d", port)
	l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		if home, _ := locate(); mine(url, home) {
			fmt.Println("看板已经开着：" + url)
			if show {
				browse(url)
			}
			return
		}
		halt("端口 %d 被占用。多半是别的项目的看板。在 .desk/config.json 里给这个项目换一个 port", port)
	}
	fmt.Println("看板：" + url + "  关掉这个窗口或按 Ctrl+C 就停止")
	if show {
		browse(url)
	}
	must(http.Serve(l, handler(port)))
}
