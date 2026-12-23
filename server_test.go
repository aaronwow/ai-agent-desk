package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/aaronwow/ai-agent-desk/store"
)

type client struct {
	*testing.T
	url string
}

func start(t *testing.T, db string) client {
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	h := httptest.NewUnstartedServer(nil)
	h.Config.Handler = newServer(s, h.Listener.Addr().(*net.TCPAddr).Port)
	h.Start()
	t.Cleanup(func() { h.Close(); s.Close() })
	return client{t, h.URL}
}

func (c client) call(method, path, body string, header ...string) (int, string) {
	c.Helper()
	r, _ := http.NewRequest(method, c.url+path, strings.NewReader(body))
	if method == "POST" {
		r.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i < len(header); i += 2 {
		if header[i] == "Host" {
			r.Host = header[i+1]
		}
		r.Header.Set(header[i], header[i+1])
	}
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		c.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

func (c client) want(code int, part, method, path, body string, header ...string) string {
	c.Helper()
	got, text := c.call(method, path, body, header...)
	if got != code || !strings.Contains(text, part) {
		c.Fatalf("%s %s %s\n要 %d %q\n得到 %d %s", method, path, body, code, part, got, text)
	}
	return text
}

// page 像网页一样操作。
func (c client) page(body string) {
	c.Helper()
	c.want(200, "", "POST", "/do", body, "Sec-Fetch-Site", "same-origin", "Origin", c.url)
}

func TestNewProjectToAccept(t *testing.T) {
	c := start(t, filepath.Join(t.TempDir(), "desk.sqlite3"))
	root := filepath.ToSlash(t.TempDir())
	c.page(`{"do":"new-project","project":"shop","name":"主题","rules":"只写 CSS"}`)
	var state struct {
		Projects []struct{ Prompt string }
	}
	if err := json.Unmarshal([]byte(c.want(200, "", "GET", "/api/state", "")), &state); err != nil {
		t.Fatal(err)
	}
	prompt := state.Projects[0].Prompt
	if !strings.Contains(prompt, c.url+"/p/SHOP/setup") || strings.Contains(prompt, "desk.sqlite3") {
		t.Fatal(prompt)
	}
	setup := c.want(200, "AGENTS.md", "GET", "/p/SHOP/setup", "")
	c.want(200, "已更新", "POST", "/do", strings.Replace(regexp.MustCompile(`(?m)^\{.*\}$`).FindString(setup), "<项目文件夹>", root, 1))
	c.want(200, "不要改", "GET", "/p/SHOP/setup", "")

	guide := c.want(200, "只写 CSS", "GET", "/p/SHOP", "")
	name := regexp.MustCompile(`ai-[a-z0-9]{6}`).FindString(guide)
	if name == "" || name == regexp.MustCompile(`ai-[a-z0-9]{6}`).FindString(c.want(200, "", "GET", "/p/SHOP", "")) {
		t.Fatal("每个对话要有不同的名字")
	}
	c.want(200, "你的名字："+name, "GET", "/p/SHOP?agent="+name, "")

	do := func(code int, part, body string) {
		t.Helper()
		c.want(code, part, "POST", "/do", strings.ReplaceAll(body, "$me", name))
	}
	do(200, "已新建 SHOP-1，修订 1", `{"agent":"$me","do":"add","project":"SHOP","title":"倒计时","accept":"手机上能看"}`)
	do(200, "手机上能看", `{"agent":"$me","do":"claim","id":"SHOP-1","files":["src/a.js"]}`)
	c.want(200, "src/a.js  SHOP-1", "GET", "/p/SHOP/locks?file=src/a.js", "")
	c.want(200, "没人占用", "GET", "/p/SHOP/locks?file=src/b.js", "")
	do(200, "进行中", `{"agent":"$me","do":"note","id":"SHOP-1","text":"一半","next":"样式"}`)
	do(200, "SHOP-1 待验收，修订 4", `{"agent":"$me","do":"finish","id":"SHOP-1","text":"好了","evidence":["src/a.js"]}`)
	do(409, "不能验收自己的交付", `{"agent":"$me","do":"accept","id":"SHOP-1","rev":4,"text":"没问题"}`)
	c.want(200, "证据：src/a.js", "GET", "/t/shop-1", "")
	c.want(200, "SHOP-1", "GET", "/p/SHOP/find?q=%E5%80%92%E8%AE%A1%E6%97%B6", "")
	c.page(`{"do":"accept","id":"SHOP-1","rev":4,"text":"看过"}`)
	c.want(200, "用户 验收通过：看过", "GET", "/t/SHOP-1", "")
	c.want(200, "没有未完成的任务", "GET", "/p/SHOP/tasks", "")
}

func TestWhoMayCall(t *testing.T) {
	c := start(t, filepath.Join(t.TempDir(), "desk.sqlite3"))
	c.page(`{"do":"new-project","project":"SHOP","name":"主题"}`)
	add := `{"agent":"x","do":"add","project":"SHOP","title":"t"}`
	c.want(403, "本机", "GET", "/api/state", "", "Host", "evil.example")
	c.want(403, "本机", "GET", "/api/state", "", "Sec-Fetch-Site", "cross-site")
	c.want(200, "<title>AgentDesk", "GET", "/", "", "Sec-Fetch-Site", "cross-site")
	c.want(403, "本机", "POST", "/do", add, "Origin", "https://evil.example")
	c.want(403, "本机", "POST", "/do", add, "Origin", "null")
	c.want(409, "Content-Type", "POST", "/do", add, "Content-Type", "text/plain")
	c.want(409, "只能在网页上", "POST", "/do", strings.Replace(add, `"x"`, `"Me"`, 1))
	c.want(409, "agent 写你的名字", "POST", "/do", strings.Replace(add, `"x"`, `""`, 1))
	c.want(409, "只能由用户", "POST", "/do", `{"agent":"x","do":"new-project","project":"P2","name":"n"}`)
	c.want(409, "没有这个操作", "POST", "/do", `{"agent":"x","do":"drop"}`)
	c.want(409, "JSON 有误", "POST", "/do", `{"agent":"x","do":"add","titel":"t"}`)
	c.want(409, "不是 UTF-8", "POST", "/do", strings.Replace(add, `"t"`, "\"\xb5\xb9\"", 1))
	c.want(409, "不是 UTF-8", "POST", "/do", strings.Replace(add, `"t"`, `"�"`, 1))
	c.want(409, "没有 project", "GET", "/p/NONE", "")
	c.want(200, "没有未完成的任务", "GET", "/p/SHOP/tasks", "")
}

// 两个服务实例打开同一个文件，连数据库自己的锁也一起测。
func TestRace(t *testing.T) {
	db := filepath.Join(t.TempDir(), "desk.sqlite3")
	servers := []client{start(t, db), start(t, db)}
	servers[0].page(`{"do":"new-project","project":"SHOP","name":"主题"}`)
	together := func(n int, body func(i int) string) (won int, texts []string) {
		var mu sync.Mutex
		var wg sync.WaitGroup
		for i := range n {
			wg.Go(func() {
				code, text := servers[i%2].call("POST", "/do", body(i))
				mu.Lock()
				defer mu.Unlock()
				if code == 200 {
					won++
				} else if code != 409 {
					t.Errorf("%d %s", code, text)
				}
				texts = append(texts, text)
			})
		}
		wg.Wait()
		return
	}
	won, texts := together(20, func(int) string { return `{"agent":"x","do":"add","project":"SHOP","title":"t"}` })
	seen := map[string]bool{}
	for _, s := range texts {
		seen[s] = true
	}
	if won != 20 || len(seen) != 20 {
		t.Fatal("任务编号重复", won, len(seen))
	}
	if won, _ := together(20, func(i int) string {
		return fmt.Sprintf(`{"agent":"ai-%d","do":"claim","id":"SHOP-1","files":["%d.js"]}`, i, i)
	}); won != 1 {
		t.Fatal("同一个任务被领取", won)
	}
	if won, _ := together(18, func(i int) string {
		return fmt.Sprintf(`{"agent":"ai-%d","do":"claim","id":"SHOP-%d","files":["same.js"]}`, i, i+2)
	}); won != 1 {
		t.Fatal("同一个文件被占用", won)
	}
}
