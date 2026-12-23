package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/aaronwow/ai-agent-desk/store"
)

//go:embed web
var web embed.FS

// me 是用户本人。只有网页能用这个名字。
const me = "me"

type server struct {
	store *store.Store
	port  int
	base  string
}

// command 是 POST /do 的全部参数，网页和 AI 共用。
type command struct {
	Agent    string    `json:"agent"`
	Do       string    `json:"do"`
	ID       string    `json:"id"`
	Rev      int       `json:"rev"`
	Project  string    `json:"project"`
	Title    *string   `json:"title"`
	Body     *string   `json:"body"`
	Accept   *string   `json:"accept"`
	Priority *int      `json:"priority"`
	Need     []string  `json:"need"`
	Unneed   []string  `json:"unneed"`
	Files    []string  `json:"files"`
	NoFiles  bool      `json:"nofiles"`
	Add      []string  `json:"add"`
	Drop     []string  `json:"drop"`
	Text     string    `json:"text"`
	Next     string    `json:"next"`
	Evidence []string  `json:"evidence"`
	Blocked  bool      `json:"blocked"`
	Into     string    `json:"into"`
	Why      string    `json:"why"`
	Number   int64     `json:"number"`
	Name     *string   `json:"name"`
	Root     *string   `json:"root"`
	Rules    *string   `json:"rules"`
	Shared   *[]string `json:"shared"`
}

func newServer(s *store.Store, port int) http.Handler {
	v := &server{s, port, fmt.Sprintf("http://127.0.0.1:%d", port)}
	files, err := fs.Sub(web, "web")
	if err != nil {
		panic(err)
	}
	m := http.NewServeMux()
	m.Handle("GET /", http.FileServerFS(files))
	m.HandleFunc("GET /ping", func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "agentdesk") })
	// 给 AI 看的纯文字
	m.HandleFunc("GET /p/{code}", v.text(func(t *store.Tx, r *http.Request) string {
		return v.guide(t.Project(r.PathValue("code")), r.URL.Query().Get("agent")) + "\n\n" + board(t, t.Project(r.PathValue("code")), false)
	}))
	m.HandleFunc("GET /p/{code}/setup", v.text(func(t *store.Tx, r *http.Request) string { return v.setup(t.Project(r.PathValue("code"))) }))
	m.HandleFunc("GET /p/{code}/tasks", v.text(func(t *store.Tx, r *http.Request) string {
		return board(t, t.Project(r.PathValue("code")), true)
	}))
	m.HandleFunc("GET /p/{code}/locks", v.text(func(t *store.Tx, r *http.Request) string {
		return locks(t, t.Project(r.PathValue("code")), r.URL.Query()["file"])
	}))
	m.HandleFunc("GET /p/{code}/find", v.text(func(t *store.Tx, r *http.Request) string {
		return results(t.Search(r.URL.Query().Get("q"), t.Project(r.PathValue("code")).Code))
	}))
	m.HandleFunc("GET /t/{id}", v.text(func(t *store.Tx, r *http.Request) string {
		return detail(t.Detail(r.PathValue("id")), r.URL.Query().Has("full"))
	}))
	// 给网页用的数据
	m.HandleFunc("GET /api/version", v.data(func(t *store.Tx, _ *http.Request) any { return t.Version() }))
	m.HandleFunc("GET /api/state", v.data(func(t *store.Tx, _ *http.Request) any {
		projects := []any{}
		for _, p := range t.Projects() {
			projects = append(projects, struct {
				store.Project
				Prompt string `json:"prompt"`
			}{p, v.prompt(p)})
		}
		return map[string]any{"version": t.Version(), "projects": projects, "tasks": append(t.Board(""), t.Ended(20)...), "asks": t.Asks("")}
	}))
	m.HandleFunc("GET /api/task/{id}", v.data(func(t *store.Tx, r *http.Request) any { return t.Detail(r.PathValue("id")) }))
	m.HandleFunc("POST /do", v.do)
	return v.guard(m)
}

// guard 只放行本机程序和自己的页面，别的网站不能借浏览器读写任务。
func (v *server) guard(next http.Handler) http.Handler {
	hosts := map[string]bool{fmt.Sprintf("127.0.0.1:%d", v.port): true, fmt.Sprintf("localhost:%d", v.port): true}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin, site := r.Header.Get("Origin"), r.Header.Get("Sec-Fetch-Site")
		foreign := origin != "" && origin != "http://"+r.Host || site == "cross-site" || site == "same-site"
		// 从别处点链接打开首页是正常的，其余跨站请求都拒绝
		landing := r.Method == http.MethodGet && r.URL.Path == "/" && origin == ""
		if !hosts[r.Host] || foreign && !landing {
			http.Error(w, "只接受本机访问", http.StatusForbidden)
			return
		}
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

func (v *server) text(view func(*store.Tx, *http.Request) string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var out string
		err := v.store.Read(func(t *store.Tx) { out = view(t, r) })
		reply(w, out, err)
	}
}

func (v *server) data(view func(*store.Tx, *http.Request) any) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var out any
		if err := v.store.Read(func(t *store.Tx) { out = view(t, r) }); err != nil {
			reply(w, "", err)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		json.NewEncoder(w).Encode(out)
	}
}

func reply(w http.ResponseWriter, out string, err error) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	var refused store.Refused
	switch {
	case errors.As(err, &refused):
		w.WriteHeader(http.StatusConflict)
		out = "没有执行：" + refused.Error()
	case err != nil:
		log.Print(err)
		w.WriteHeader(http.StatusInternalServerError)
		out = "出错了，没有执行：" + err.Error()
	}
	io.WriteString(w, out+"\n")
}

var agentRule = regexp.MustCompile(`^[\p{L}\p{N}_.:@-]{1,96}$`)

func (v *server) do(w http.ResponseWriter, r *http.Request) {
	bad := func(message string) { reply(w, "", store.Refused(message)) }
	// 要求 JSON 类型，别的网站发这种请求必须先问过浏览器，会被挡下
	if kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); kind != "application/json" {
		bad("请求头要写 Content-Type: application/json")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		bad("内容超过 1 MB")
		return
	}
	if !utf8.Valid(body) || bytes.ContainsRune(body, utf8.RuneError) {
		bad("文字不是 UTF-8，中文会变成乱码。用标准输入传 JSON，不要写在命令行参数里")
		return
	}
	var c command
	d := json.NewDecoder(bytes.NewReader(body))
	d.DisallowUnknownFields()
	if err := d.Decode(&c); err != nil {
		bad("JSON 有误：" + err.Error())
		return
	}
	if r.Header.Get("Sec-Fetch-Site") == "same-origin" {
		c.Agent = me
	} else if strings.EqualFold(c.Agent, me) {
		bad("me 是用户本人，只能在网页上操作")
		return
	}
	if !agentRule.MatchString(c.Agent) {
		bad("agent 写你的名字，只能用文字、数字和 _ . : @ -，最多 96 位")
		return
	}
	var out string
	err = v.store.Write(func(t *store.Tx) { out = v.apply(t, c) })
	reply(w, out, err)
}

func refuse(message string) { panic(store.Refused(message)) }

func (v *server) apply(t *store.Tx, c command) string {
	edit := store.TaskEdit{Title: c.Title, Body: c.Body, Acceptance: c.Accept, Priority: c.Priority, Need: c.Need, Unneed: c.Unneed}
	title := ""
	if c.Title != nil {
		title = *c.Title
	}
	var k store.Task
	var ready []string
	switch c.Do {
	case "add":
		k = t.Create(c.Agent, c.Project, edit)
		return fmt.Sprintf("已新建 %s，修订 %d", k.ID, k.Revision)
	case "edit":
		k = t.Edit(c.Agent, c.ID, c.Rev, edit)
	case "claim":
		k = t.Claim(c.Agent, c.ID, c.Files, c.NoFiles)
		return "已领取\n\n" + detail(t.Detail(k.ID), false)
	case "files":
		k = t.Adjust(c.Agent, c.ID, c.Add, c.Drop)
		return "现在占用：" + join(t.Detail(k.ID).Files)
	case "note":
		k = t.Progress(c.Agent, c.ID, c.Text, c.Next, c.Evidence)
	case "finish":
		k = t.Finish(c.Agent, c.ID, c.Text, c.Evidence)
	case "handoff":
		k = t.Handoff(c.Agent, c.ID, c.Text, c.Next, c.Blocked)
	case "accept", "return":
		k, ready = t.Review(c.Agent, c.ID, c.Rev, c.Text, c.Do == "accept")
	case "release":
		k = t.Release(c.Agent, c.ID, c.Text)
	case "pause":
		k = t.Pause(c.Agent, c.ID, c.Text)
	case "resume":
		k = t.Resume(c.Agent, c.ID)
	case "close":
		k = t.CloseTask(c.Agent, c.ID, c.Rev, c.Text, c.Into)
	case "reopen":
		k = t.Reopen(c.Agent, c.ID, c.Rev, c.Text)
	case "ask":
		return fmt.Sprintf("已登记，第 %d 件。用户会在网页上看到", t.AddAsk(c.Agent, c.Project, title, c.Why, c.ID))
	case "answer":
		t.Answer(c.Agent, c.Number, c.Text)
		return fmt.Sprintf("第 %d 件已处理", c.Number)
	case "project":
		p := t.EditProject(c.Agent, c.Project, store.ProjectEdit{Name: c.Name, Root: c.Root, Rules: c.Rules, Shared: c.Shared})
		return "已更新 " + p.Code
	case "new-project", "archive-project", "restore-project":
		if c.Agent != me {
			refuse("新建和归档 project 只能由用户在网页上操作")
		}
		switch c.Do {
		case "archive-project":
			t.ArchiveProject(c.Agent, c.Project)
			return "已归档"
		case "restore-project":
			t.RestoreProject(c.Agent, c.Project)
			return "已恢复"
		}
		name := ""
		if c.Name != nil {
			name = *c.Name
		}
		p := t.AddProject(c.Agent, c.Project, name)
		if c.Root != nil || c.Rules != nil || c.Shared != nil {
			t.EditProject(c.Agent, p.Code, store.ProjectEdit{Root: c.Root, Rules: c.Rules, Shared: c.Shared})
		}
		return "已新建 " + p.Code
	default:
		refuse("没有这个操作：" + c.Do)
	}
	out := fmt.Sprintf("%s %s，修订 %d", k.ID, store.Label[k.Lane], k.Revision)
	if len(ready) > 0 {
		out += "\n前置已齐，可以开始：" + strings.Join(ready, "、")
	}
	return out
}
