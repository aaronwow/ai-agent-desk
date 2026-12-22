package cmd_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/util/grand"
	"github.com/gogf/gf/v2/util/guid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"gandi.icu/agent-desk/internal/cmd"
	"gandi.icu/agent-desk/internal/service/access"
	"gandi.icu/agent-desk/internal/service/auth"
	"gandi.icu/agent-desk/internal/service/stream"
	"gandi.icu/agent-desk/internal/testutil"
)

// app 是一个完整运行的服务，路由与正式启动时相同。
type app struct {
	t    *testing.T
	base string
}

func startApp(t *testing.T) *app {
	t.Helper()
	ctx, cancel := context.WithCancel(testutil.Setup(t))
	server, hub := g.Server(guid.S()), stream.NewHub()
	server.SetAddr("127.0.0.1:0")
	server.SetDumpRouterMap(false)
	cmd.RegisterRoutes(server, hub, cmd.Options{DevLogin: true, SessionLife: time.Hour, AllowedHosts: []string{"127.0.0.1"}, WebRoot: t.TempDir()})
	go hub.Listen(ctx)
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cancel(); _ = server.Shutdown() })
	return &app{t: t, base: fmt.Sprintf("http://127.0.0.1:%d", server.GetListenedPort())}
}

type bearer struct{ token string }

func (b bearer) RoundTrip(request *http.Request) (*http.Response, error) {
	request = request.Clone(request.Context())
	request.Header.Set("Authorization", "Bearer "+b.token)
	return http.DefaultTransport.RoundTrip(request)
}

func (a *app) connect(token string) (*mcp.ClientSession, error) {
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	return client.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint: a.base + "/mcp", HTTPClient: &http.Client{Transport: bearer{token}}, MaxRetries: -1, DisableStandaloneSSE: true,
	}, nil)
}

func (a *app) call(session *mcp.ClientSession, name string, args map[string]any) (string, bool) {
	a.t.Helper()
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		a.t.Fatalf("%s: %v", name, err)
	}
	return result.Content[0].(*mcp.TextContent).Text, result.IsError
}

func (a *app) must(session *mcp.ClientSession, name string, args map[string]any) string {
	a.t.Helper()
	text, failed := a.call(session, name, args)
	if failed {
		a.t.Fatalf("%s 应当成功：%s", name, text)
	}
	return text
}

func (a *app) post(cookie, path string, body any, headers map[string]string) (int, map[string]any) {
	a.t.Helper()
	raw, _ := json.Marshal(body)
	request, _ := http.NewRequest(http.MethodPost, a.base+path, bytes.NewReader(raw))
	request.Header.Set("Content-Type", "application/json")
	if cookie != "" {
		request.Header.Set("Cookie", "agentdesk_session="+cookie)
	}
	for key, value := range headers {
		if key == "Host" {
			request.Host = value
		}
		request.Header.Set(key, value)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		a.t.Fatal(err)
	}
	defer response.Body.Close()
	content, _ := io.ReadAll(response.Body)
	out := map[string]any{}
	_ = json.Unmarshal(content, &out)
	return response.StatusCode, out
}

func signIn(t *testing.T, name string) (cookie string, account auth.Account) {
	t.Helper()
	unique := guid.S()
	session, err := auth.New(auth.Config{SessionLife: time.Hour}).SignIn(context.Background(), auth.ExternalIdentity{
		Provider: "test", Subject: unique, Email: unique + "@example.test", Name: name,
	})
	if err != nil {
		t.Fatal(err)
	}
	return session.Token, session.User
}

var claimID = regexp.MustCompile(`claim_id=([0-9a-f-]{36})`)

func TestTwoAgentsThroughMCP(t *testing.T) {
	a, world := startApp(t), testutil.NewWorld(t)
	_, _, builderToken := world.AgentToken("施工")
	_, _, reviewerToken := world.AgentToken("验收")
	_, _, readerToken := world.AgentToken("只读", access.ScopeRead)

	cookie, _ := signIn(t, "路人")
	ownerSession, err := auth.New(auth.Config{SessionLife: time.Hour}).SignIn(context.Background(), ownerIdentity(t, world))
	if err != nil {
		t.Fatal(err)
	}
	events := a.listen(ownerSession.Token, world.Project)

	builder, err := a.connect(builderToken)
	if err != nil {
		t.Fatal(err)
	}
	reviewer, err := a.connect(reviewerToken)
	if err != nil {
		t.Fatal(err)
	}
	if text := a.must(builder, "project_brief", nil); !strings.Contains(text, "你是 施工") {
		t.Fatal(text)
	}
	created := a.must(builder, "create_task", map[string]any{"title": "首页倒计时", "acceptance": []string{"手机上不溢出"}, "request_id": "one"})
	key := strings.Fields(created)[0]
	if again := a.must(builder, "create_task", map[string]any{"title": "首页倒计时", "acceptance": []string{"手机上不溢出"}, "request_id": "one"}); !strings.HasPrefix(again, key+" ") {
		t.Fatalf("重试建出了新任务：%s", again)
	}
	claimed := a.must(builder, "claim", map[string]any{"key": key, "revision": 1, "resources": []string{"file:sections/countdown.liquid", "theme:preview"}})
	id := claimID.FindStringSubmatch(claimed)[1]
	if text, failed := a.call(reviewer, "claim", map[string]any{"key": key, "revision": 1, "resources": []string{"a/b"}}); !failed || !strings.Contains(text, "最新修订是 2") {
		t.Fatal(text)
	}
	if text := a.must(reviewer, "task_brief", map[string]any{"key": key}); strings.Contains(text, id) {
		t.Fatal("别人能看到领取编号")
	}
	a.must(builder, "checkpoint", map[string]any{"key": key, "revision": 2, "claim_id": id, "done": "写好结构", "next": "做样式"})
	a.must(builder, "finish", map[string]any{"key": key, "revision": 3, "claim_id": id, "done": "完成",
		"evidence": []map[string]any{{"kind": "test", "ref": "theme check 通过"}}})
	if text, failed := a.call(builder, "accept", map[string]any{"key": key, "revision": 4, "reason": "自己看过"}); !failed || !strings.Contains(text, "不能验收自己的交付") {
		t.Fatal(text)
	}
	a.must(reviewer, "accept", map[string]any{"key": key, "revision": 4, "reason": "手机宽度 375 检查通过"})

	want := []string{"create", "claim", "checkpoint", "finish", "accept"}
	for i := 0; i < len(want); {
		select {
		case event := <-events:
			if event["taskKey"] == "" { // 前面建 AI 身份的记录
				continue
			}
			if event["action"] != want[i] {
				t.Fatalf("页面收到 %v，应为 %s", event, want[i])
			}
			i++
		case <-time.After(5 * time.Second):
			t.Fatalf("页面没有收到 %s", want[i])
		}
	}

	reader, err := a.connect(readerToken)
	if err != nil {
		t.Fatal(err)
	}
	tools, err := reader.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range tools.Tools {
		if tool.Name == "claim" || tool.Name == "accept" || tool.Name == "plan" {
			t.Fatalf("只读 AI 看到了 %s", tool.Name)
		}
	}
	if status, _ := a.post(cookie, "/api/v1/tasks/list", map[string]any{"projectId": world.Project}, nil); status != http.StatusNotFound {
		t.Fatalf("外人读取返回 %d", status)
	}
	if _, err = a.connect("adk_wrong"); err == nil {
		t.Fatal("错误令牌应当连不上")
	}
}

func ownerIdentity(t *testing.T, world *testutil.World) auth.ExternalIdentity {
	t.Helper()
	row, err := g.DB().GetOne(context.Background(), `SELECT provider, subject FROM user_identity WHERE user_id = ?`, world.OwnerID)
	if err != nil {
		t.Fatal(err)
	}
	return auth.ExternalIdentity{Provider: row["provider"].String(), Subject: row["subject"].String()}
}

// listen 像页面一样接收实时事件。
func (a *app) listen(cookie string, projectID int64) <-chan map[string]any {
	a.t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	request, _ := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/api/v1/projects/%d/stream", a.base, projectID), nil)
	request.Header.Set("Cookie", "agentdesk_session="+cookie)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		a.t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK || response.Header.Get("Content-Type") != "text/event-stream" {
		a.t.Fatalf("实时接口返回 %d %s", response.StatusCode, response.Header.Get("Content-Type"))
	}
	a.t.Cleanup(func() { cancel(); response.Body.Close() })
	out := make(chan map[string]any, 100)
	go func() {
		scanner := bufio.NewScanner(response.Body)
		for scanner.Scan() {
			if data, found := strings.CutPrefix(scanner.Text(), "data: "); found {
				event := map[string]any{}
				if json.Unmarshal([]byte(data), &event) == nil {
					out <- event
				}
			}
		}
	}()
	return out
}

func TestHTTPGuards(t *testing.T) {
	a := startApp(t)
	cookie, account := signIn(t, "负责人")
	status, body := a.post(cookie, "/api/v1/auth/session", nil, nil)
	if status != http.StatusOK || body["data"].(map[string]any)["user"].(map[string]any)["name"] != account.Name {
		t.Fatal(status, body)
	}
	if status, _ = a.post("", "/api/v1/projects/list", nil, nil); status != http.StatusUnauthorized {
		t.Fatalf("未登录返回 %d", status)
	}
	if status, _ = a.post(cookie, "/api/v1/projects/list", nil, map[string]string{"Origin": "https://evil.example", "Sec-Fetch-Site": "cross-site"}); status != http.StatusForbidden {
		t.Fatalf("跨站写入返回 %d", status)
	}
	if status, _ = a.post(cookie, "/api/v1/projects/list", nil, map[string]string{"Host": "evil.example"}); status != http.StatusForbidden {
		t.Fatalf("未知域名返回 %d", status)
	}
	key := "H" + strings.ToUpper(grand.Letters(8))
	status, body = a.post(cookie, "/api/v1/projects/create", map[string]any{"key": key, "name": "接口测试"}, nil)
	if status != http.StatusOK {
		t.Fatal(status, body)
	}
	id := body["data"].(map[string]any)["id"]
	create := map[string]any{"projectId": id, "title": "真人建的任务", "acceptance": []string{"一", "二"}, "fields": map[string]string{"页面": "首页"}}
	_, body = a.post(cookie, "/api/v1/tasks/create", create, map[string]string{"Idempotency-Key": "k1"})
	task := body["data"].(map[string]any)["key"]
	_, body = a.post(cookie, "/api/v1/tasks/create", create, map[string]string{"Idempotency-Key": "k1"})
	if body["data"].(map[string]any)["key"] != task {
		t.Fatal("重试建出了新任务", body)
	}
	status, body = a.post(cookie, "/api/v1/tasks/edit", map[string]any{"projectId": id, "key": task, "revision": 1, "title": "改名", "dueOn": "2027-01-31"}, nil)
	if status != http.StatusOK {
		t.Fatal(status, body)
	}
	status, body = a.post(cookie, "/api/v1/tasks/edit", map[string]any{"projectId": id, "key": task, "revision": 1, "title": "迟到"}, nil)
	if status != http.StatusConflict || body["data"].(map[string]any)["revision"] != float64(2) {
		t.Fatal("冲突应带最新内容", status, body)
	}
	_, body = a.post(cookie, "/api/v1/tasks/get", map[string]any{"projectId": id, "key": task}, nil)
	detail := body["data"].(map[string]any)
	if detail["title"] != "改名" || detail["dueOn"] != "2027-01-31" || len(detail["acceptance"].([]any)) != 2 || detail["fields"].(map[string]any)["页面"] != "首页" {
		t.Fatal("没填的项不应被清空", detail)
	}
	if status, _ = a.post(cookie, "/api/v1/auth/logout", nil, nil); status != http.StatusOK {
		t.Fatal(status)
	}
	if status, _ = a.post(cookie, "/api/v1/auth/session", nil, nil); status != http.StatusUnauthorized {
		t.Fatalf("退出后仍可用 %d", status)
	}
}
