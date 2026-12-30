package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	neturl "net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// 编译出真正的程序，装进临时项目，用真实命令跑。每个用例有自己的项目，全部并行。

var exe string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "desk-bin-")
	must(err)
	exe = filepath.Join(dir, exeName())
	if out, err := exec.Command("go", "build", "-o", exe, ".").CombinedOutput(); err != nil {
		fmt.Println(string(out))
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

type P struct {
	*testing.T
	dir string
}

func setup(t *testing.T, opts ...string) *P {
	t.Parallel()
	p := &P{t, filepath.Join(t.TempDir(), "项目 a")}
	p.put("AGENTS.md", "# 规范\n\n用制表符。\n")
	p.put("src/a.txt", "1\n")
	if !strings.Contains(fmt.Sprint(opts), "nogit") {
		p.sh(true, "git", "init", "-q")
		p.commit()
	}
	p.sh(true, exe, "init")
	if strings.Contains(fmt.Sprint(opts), "game") {
		copyTree("skills/game", filepath.Join(p.dir, ".desk/skills/game"))
	}
	return p
}

func (p *P) in(dir string, name string, args ...string) (string, int) {
	p.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	out, err := cmd.CombinedOutput()
	if err != nil && cmd.ProcessState == nil {
		p.Fatalf("运行不了 %s：%v", name, err)
	}
	if strings.Contains(string(out), "goroutine ") {
		p.Fatalf("%s %v 崩溃了\n%s", name, args, out)
	}
	return string(out), cmd.ProcessState.ExitCode()
}

func (p *P) sh(ok bool, name string, args ...string) string {
	p.Helper()
	out, code := p.in(p.dir, name, args...)
	if (code == 0) != ok {
		p.Fatalf("%s %q 退出码 %d\n%s", filepath.Base(name), args, code, out)
	}
	return out
}

func (p *P) commit() {
	p.Helper()
	p.sh(true, "git", "add", "-A")
	p.sh(true, "git", "commit", "-qm", "x")
}

func (p *P) path(name string) string { return filepath.Join(p.dir, name) }

func (p *P) put(name, text string) {
	p.Helper()
	must(os.MkdirAll(filepath.Dir(p.path(name)), 0o755))
	must(os.WriteFile(p.path(name), []byte(text), 0o644))
}

func (p *P) get(name string) string {
	data, err := os.ReadFile(p.path(name))
	if err != nil {
		return "（没有这个文件）"
	}
	return string(data)
}

func (p *P) args(who, line string, rest []string) []string {
	args := append(strings.Fields(line), rest...)
	if who != "" {
		args = append([]string{args[0], "--as", who}, args[1:]...)
	}
	return args
}

// yes 要求成功，no 要求被规则拦下（退出码 2）并且提示里有 has。line 按空格切，rest 原样传。
func (p *P) yes(who, line string, rest ...string) string {
	p.Helper()
	return p.sh(true, p.path(".desk/"+exeName()), p.args(who, line, rest)...)
}

func (p *P) no(has, who, line string, rest ...string) string {
	p.Helper()
	out, code := p.in(p.dir, p.path(".desk/"+exeName()), p.args(who, line, rest)...)
	if code != 2 || !strings.Contains(out, has) {
		p.Fatalf("%s %s 应该被拦下并提到“%s”，实际退出码 %d\n%s", who, line, has, code, out)
	}
	return out
}

func (p *P) has(text, want string) {
	p.Helper()
	if !strings.Contains(text, want) {
		p.Fatalf("应该有“%s”\n%s", want, text)
	}
}

func (p *P) hasNot(text, bad string) {
	p.Helper()
	if strings.Contains(text, bad) {
		p.Fatalf("不应该有“%s”\n%s", bad, text)
	}
}

func (p *P) job(title, scope string, more ...string) {
	p.Helper()
	p.yes("lead", "add", append([]string{"任务" + title, "--goal", "目标", "--accept", "a.txt 是 2", "--scope", scope}, more...)...)
}

func (p *P) conf(change func(c *Config)) {
	c := readConfig(p.path(".desk"))
	change(&c)
	c.save(p.path(".desk"))
}

var report4 = []string{"--did", "改了 a", "--checked", "看过文件", "--untested", "无", "--slow", "无", "--learned", "无"}

// ---- 安装 ----

func TestAttachRestoresEveryByte(t *testing.T) {
	p := setup(t)
	for _, old := range []string{"", "# a", "# a\n", "# a\r\n\r\nb\r\n", "\ufeff# bom\n", "中文\n\n\n", "a\r\nb\nc"} {
		p.yes("", "detach")
		p.put("AGENTS.md", old)
		p.put("CLAUDE.md", old)
		p.yes("", "attach")
		now := p.get("AGENTS.md")
		if !strings.HasPrefix(now, old) || !strings.Contains(now, ".desk/START.md") || !strings.Contains(p.get("CLAUDE.md"), ".desk/START.md") {
			t.Fatalf("接入不对：%q", now)
		}
		p.yes("", "attach")
		if now != p.get("AGENTS.md") {
			t.Fatal("重复接入不应再加一段")
		}
		p.yes("", "detach")
		if p.get("AGENTS.md") != old || p.get("CLAUDE.md") != old {
			t.Fatalf("没恢复成原样：%q", old)
		}
	}
	p.yes("", "attach")
	p.put("AGENTS.md", p.get("AGENTS.md")+"后来加的\n")
	p.yes("", "detach")
	if p.get("AGENTS.md") != "a\r\nb\nc后来加的\n" {
		t.Fatalf("接入后加的内容要留下：%q", p.get("AGENTS.md"))
	}
	os.Remove(p.path("AGENTS.md"))
	p.put("CLAUDE.md", "@AGENTS.md\n")
	p.yes("", "attach")
	if p.get("CLAUDE.md") != "@AGENTS.md\n" {
		t.Fatal("已经引用 AGENTS.md 的 CLAUDE.md 不用动")
	}
	p.yes("", "detach")
	if exists(p.path("AGENTS.md")) {
		t.Fatal("接入时新建的文件要删掉")
	}
}

func TestUpgradeKeepsProjectFiles(t *testing.T) {
	p := setup(t, "game")
	p.job("甲", "src", "--role", "eng-ui")
	p.put(".desk/notes/all.md", "只属于本项目\n")
	p.put(".desk/START.md", "改过")
	p.put(".desk/prompts/old.md", "旧版才有的")
	m := map[string]string{}
	must(json.Unmarshal([]byte(p.get(".desk/data/manifest.json")), &m))
	m["prompts/old.md"] = sum([]byte("旧版才有的"))
	p.put(".desk/data/manifest.json", compact(m))
	p.conf(func(c *Config) { c.Port = 9999 })
	p.has(p.sh(true, exe, "init"), "START.md")
	p.has(p.get(".desk/START.md"), "先读这里")
	if l, _ := filepath.Glob(p.path(".desk/data/replaced-*/START.md")); len(l) != 1 {
		t.Fatal("项目里改过的系统文件要留一份")
	}
	if exists(p.path(".desk/prompts/old.md")) || readConfig(p.path(".desk")).Port != 9999 {
		t.Fatal("旧版多出的文件要清掉，设置要保留")
	}
	p.has(p.yes("", "list"), "甲")
	p.has(p.yes("lead", "start"), ".desk/notes/all.md")
	p.hasNot(p.sh(true, exe, "init"), "改过，旧的放在")
	p.has(p.yes("", "init"), "已升级") // 用项目里那一份升级自己
}

func TestInstallRefusesWrongPlaces(t *testing.T) {
	p := setup(t)
	if out, code := p.in(p.path("src"), exe, "init"); code != 2 || !strings.Contains(out, "已经装了") {
		t.Fatal(out)
	}
	other := filepath.Join(p.TempDir(), "b")
	must(os.MkdirAll(filepath.Join(other, ".desk/别人的"), 0o755))
	if out, code := p.in(other, exe, "init"); code != 2 || exists(filepath.Join(other, "AGENTS.md")) || exists(filepath.Join(other, ".desk/data")) {
		t.Fatal(out)
	}
	if out, code := p.in(p.TempDir(), exe, "status"); code != 2 || !strings.Contains(out, "desk init") {
		t.Fatal(out)
	}
}

func TestUpgradeWhileBoardIsRunning(t *testing.T) {
	p := setup(t)
	p.board()
	p.has(p.sh(true, exe, "init"), "已升级")
	p.has(p.yes("", "status"), "还没有任务")
}

// ---- 任务流转 ----

func TestWholeLife(t *testing.T) {
	p := setup(t)
	p.has(p.yes("lead", "start"), "setup.md")
	p.job("甲", "src/b.txt")
	p.has(p.yes("worker", "start"), "take T1 --as worker")
	p.yes("worker", "take T1")
	p.put("src/a.txt", "2\n")
	p.has(p.yes("worker", "changes 1"), "范围外 src/a.txt")
	p.no("src/a.txt", "worker", "finish 1", report4...)
	p.no("为什么", "worker", "scope 1 --add src")
	p.yes("worker", "scope 1 --add src --why 就是改它")
	p.yes("worker", "finish 1", report4...)
	p.no("不能验收自己", "worker", "accept 1 我自己看过了没问题")
	p.no("没有验收权限", "worker/2", "accept 1 我替他看过了没问题")
	p.has(p.yes("reviewer", "next"), "T1")
	p.yes("reviewer", "return 1 数字应该是3，现在是2")
	p.job("乙", "docs", "--layer", "0")
	p.has(p.yes("worker", "take"), "T1 任务甲") // 退回的排最前
	p.put("src/a.txt", "3\n")
	p.commit()
	p.yes("worker", "finish 1", report4...)
	p.has(p.yes("lead", "accept 1 打开文件看过，是3"), "T2")
	p.has(p.yes("", "times 1"), "退回 1 次")
}

func TestParallelLines(t *testing.T) {
	p := setup(t)
	p.job("甲", "src")
	p.job("乙", "docs")
	p.job("丙", "src/a.txt")
	p.has(p.yes("lead", "next"), "可以同时开工")
	p.yes("worker", "take T1")
	p.no("你手上还有 T1", "worker", "take T2")
	p.no("碰到一起", "worker/2", "take T3")
	p.has(p.yes("lead", "next"), "等别人改完文件")
	p.has(p.yes("worker/2", "take"), "T2 任务乙") // 自动跳过撞车的
	p.no("碰到一起", "worker/2", "scope 2 --add src/a.txt --why 顺便")
	p.put("src/a.txt", "2\n")
	p.put("docs/b.md", "新\n")
	p.hasNot(p.yes("worker", "changes 1"), "docs/b.md")
	p.has(p.yes("worker", "finish 1", report4...), "改了 1 个文件")
	p.yes("worker", "take T3") // 甲交付后文件放出来了
	p.has(p.yes("worker/2", "finish 2", report4...), "改了 1 个文件")
	if r := p.db(func(d *Desk) Result { return d.get(2).result() }); fmt.Sprint(r.Files) != "[docs/b.md]" {
		t.Fatalf("乙的清单混进了别人的：%v", r.Files)
	}
}

func (p *P) db(ask func(d *Desk) Result) Result {
	d := &Desk{home: p.path(".desk"), root: p.dir, roles: map[string]Role{}, conf: readConfig(p.path(".desk"))}
	db, err := openDB(p.path(".desk/data/desk.sqlite3"))
	must(err)
	defer db.Close()
	d.db = db
	return ask(d)
}

func TestSharedFilesAndLimit(t *testing.T) {
	p := setup(t)
	p.conf(func(c *Config) { c.Shared, c.MaxRunning = []string{"src/list.txt", "src/reg.txt"}, 2 })
	p.job("甲", "src/a.txt", "--scope", "src/list.txt")
	p.job("乙", "src/b.txt", "--scope", "src/list.txt")
	p.job("丙", "docs")
	p.yes("worker", "take T1")
	p.yes("worker/2", "take T2")
	p.no("上限", "worker/3", "take T3")
	p.put("src/list.txt", "登记\n")
	p.yes("worker", "finish 1", report4...)
	p.yes("worker/3", "take T3")
	p.put("src/reg.txt", "没人认领的登记\n")
	p.yes("worker/2", "finish 2", report4...) // 公用文件变了不算越界，但要提醒
	p.has(p.yes("", "show 2"), "公用文件也有变化")
}

func TestManyTakeAtOnce(t *testing.T) {
	p := setup(t)
	p.job("甲", "src")
	got := make(chan int, 8)
	for i := range 8 {
		go func() {
			code := -1
			defer func() { got <- code }() // 中途失败也要交差，否则外面一直等
			_, code = p.in(p.dir, p.path(".desk/"+exeName()), "take", "T1", "--as", fmt.Sprintf("worker/%d", i))
		}()
	}
	won := 0
	for range 8 {
		if c := <-got; c == 0 {
			won++
		} else if c != 2 {
			t.Errorf("退出码 %d", c)
		}
	}
	if won != 1 {
		t.Fatalf("应该只有一个领到，实际 %d 个", won)
	}
}

func TestWorktreeSharesTasks(t *testing.T) {
	p := setup(t)
	p.commit()
	p.job("甲", "src")
	p.job("乙", "docs")
	tree := filepath.Join(p.TempDir(), "树")
	p.sh(true, "git", "worktree", "add", "-q", tree)
	run := func(args ...string) (string, int) { return p.in(tree, p.path(".desk/"+exeName()), args...) }
	out, code := run("start", "--as", "worker")
	p.has(out, "任务甲")
	p.has(out, filepath.ToSlash(p.path(".desk/prompts/worker.md")))
	if out, code = run("take", "T1", "--as", "worker"); code != 0 {
		t.Fatal(out)
	}
	must(os.WriteFile(filepath.Join(tree, "src/a.txt"), []byte("2\n"), 0o644))
	p.no("回到那里", "worker", "finish 1", report4...)
	p.yes("worker/2", "take T2")
	p.put("docs/x.md", "1")
	if out, code = run(append([]string{"finish", "1", "--as", "worker"}, report4...)...); code != 0 || !strings.Contains(out, "改了 1 个文件") {
		t.Fatal(out)
	}
	p.yes("worker/2", "finish 2", report4...)
}

func TestChangesBeforeTakeAreNotBlamed(t *testing.T) {
	p := setup(t)
	p.put("old.txt", "别人没提交的")
	p.put("src/a.txt", "别人改到一半")
	p.job("甲", "src")
	p.yes("worker", "take")
	p.has(p.yes("worker", "changes 1"), "没有改动")
	p.put("src/b.txt", "新")
	os.Remove(p.path("src/a.txt"))
	out := p.yes("worker", "changes 1")
	p.has(out, "src/a.txt")
	p.has(out, "src/b.txt")
	p.hasNot(out, "old.txt")
}

func TestHandoffKeepsFiles(t *testing.T) {
	p := setup(t)
	p.job("甲", "src")
	p.yes("worker", "take")
	p.put("src/a.txt", "2\n")
	p.yes("worker", "handoff 1 先停在这里 --then 接着改a")
	p.commit()
	p.has(p.yes("worker", "take"), "接着改a")
	p.has(p.yes("worker", "finish 1", report4...), "改了 1 个文件")
}

func TestUserToldTaskSkipsApproval(t *testing.T) {
	p := setup(t)
	p.has(p.yes("worker", "add 顺便发现的 --accept 好"), "待定")
	p.no("负责人决定", "worker", "approve 1")
	p.no("负责人决定", "worker", "pause 1 不想做")
	p.no("身份", "", "add 没身份")
	p.has(p.yes("worker", "add 用户说的 --accept 好 --scope src --from-user"), "待做")
	p.yes("worker", "take T2")
	p.yes("lead", "approve 1")
	p.no("还没定要改哪些文件", "worker/2", "take T1")
	p.yes("worker/2", "take T1 --scope 无")
	p.yes("lead", "add 没写完成条件")
	p.no("没写怎么算完成", "worker/3", "take T3 --scope docs")
}

func TestNeedsMergeSplit(t *testing.T) {
	p := setup(t)
	for _, n := range []string{"甲", "乙", "丙"} {
		p.job(n, "src")
	}
	p.yes("lead", "need 2 --add 1")
	p.yes("lead", "need 3 --add 2")
	p.no("互相等待", "lead", "need 1 --add 3")
	p.no("前置还没完成", "lead", "pick 3 想先做")
	p.no("前置还没完成", "worker", "take 3")
	p.no("T2", "lead", "close 1 不要了")
	p.yes("lead", "merge 1 2 --why 同一件事")
	p.has(p.yes("", "show 1"), "并入 T2")
	p.has(p.yes("", "list"), "等前置 T1")
	p.no("已并入", "lead", "reopen 2 再来")
	p.put("parts.json", `[{"title":"前半","accept":"好"},{"title":"后半","accept":"好"}]`)
	p.yes("lead", "split 3 parts.json --why 太大")
	p.has(p.yes("", "list --q 丙"), "等前置 T1、T4、T5")
	p.yes("lead", "add 别的岗位 --role reviewer")
	p.no("只归一个岗位", "lead", "merge 1 6 --why 试试")
	p.has(p.yes("", "list"), "T6") // 失败的合并不留下一半
}

func TestQuestions(t *testing.T) {
	p := setup(t)
	p.job("甲", "src")
	p.no("只有负责人能问用户", "worker", "ask 用红色吗 --user")
	p.yes("worker", "ask 用红色吗 --options 红 蓝 --task T1")
	p.has(p.yes("lead", "next"), "先答复岗位的提问")
	p.no("负责人决定", "worker", "answer 1 红")
	p.yes("lead", "escalate 1 只有他知道喜好")
	p.no("用户本人", "lead", "answer 1 红")
	p.yes("lead", "answer 1 红 --from-user")
	p.has(p.yes("", "asks"), "没有等答复")
	p.has(p.yes("", "show 1"), "用户：红")
}

func TestChecksBlockDelivery(t *testing.T) {
	p := setup(t)
	find := "grep -q 2 src/a.txt"
	if runtime.GOOS == "windows" {
		find = `findstr /c:"2" "src\a.txt"`
	}
	p.conf(func(c *Config) { c.Checks = []Check{{Name: "数字", When: []string{"src/**"}, Cmd: find}} })
	p.job("甲", "src")
	p.yes("worker", "take")
	p.put("src/a.txt", "9\n")
	p.no("没通过", "worker", "finish 1", report4...)
	p.put("src/a.txt", "2\n")
	p.yes("worker", "finish 1", report4...)
	p.has(p.yes("", "times"), "检查/数字")
}

func TestWithoutGit(t *testing.T) {
	p := setup(t, "nogit")
	p.job("甲", "src")
	p.yes("worker", "take")
	p.no("--files", "worker", "finish 1", report4...)
	p.yes("worker", "finish 1 --files src/a.txt", report4...)
}

func TestFactsDoctorBackup(t *testing.T) {
	p := setup(t)
	p.no("evidence", "lead", "learn build/cache 缓存 可以复用")
	p.yes("lead", "learn build/cache 缓存 可以复用 --evidence 量过两次")
	p.no("--update", "lead", "learn build/cache 缓存 换版本后不能复用 --evidence 量过三次")
	p.yes("lead", "learn build/cache 缓存 换版本后不能复用 --evidence 量过三次 --update")
	out := p.yes("", "recall 缓存")
	p.has(out, "换版本后")
	p.hasNot(out, "可以复用")
	p.hasNot(p.yes("", "doctor"), "有问题")
	must(os.MkdirAll(p.path(".desk/skills/外层/里层"), 0o755))
	p.no("多套了一层", "", "doctor")
	p.yes("", "backup copy.sqlite3")
	p.no("已存在", "", "backup copy.sqlite3")
}

func TestWrongUsage(t *testing.T) {
	p := setup(t)
	p.no("没有 fly 这个命令", "", "fly")
	p.no("没有 --color 这个选项", "lead", "add 甲甲 --color 红")
	p.no("参数个数不对", "lead", "pause 1")
	p.no("还要写 --did", "worker", "finish 1")
	p.no("没有 cook 这个岗位", "cook", "start")
	p.no("没有任务 T9", "", "show 9")
	p.put("长文.txt", "\ufeff第一行\n第二行\n")
	p.yes("lead", "add 甲甲 --goal @长文.txt")
	p.has(p.yes("", "show 1"), "第一行\n第二行")
}

// ---- 计时与改进 ----

func TestRunKeepsExitCodeAndQueues(t *testing.T) {
	p := setup(t)
	p.conf(func(c *Config) { c.Heavy = []string{"build"} })
	p.job("甲", "src")
	p.yes("worker", "take")
	p.no("没有“compile”这个操作名", "worker", "run compile -- git --version")
	p.has(p.yes("worker", "run build -- git --version"), "git version")
	if out, code := p.in(p.dir, p.path(".desk/"+exeName()), "run", "--as", "worker", "build", "--", "git", "rev-parse", "-q", "--verify", "没有"); code != 1 {
		t.Fatalf("退出码应原样保留 %d\n%s", code, out)
	}
	p.has(p.yes("", "times 1"), "失败")
	// 占住唯一的名额，第二个要等到放开
	f, err := os.OpenFile(p.path(".desk/data/heavy-0"), os.O_RDWR|os.O_CREATE, 0o644)
	must(err)
	if !tryLock(f) {
		t.Fatal("锁不上")
	}
	time.AfterFunc(2500*time.Millisecond, func() { f.Close() })
	start := time.Now()
	out := p.yes("worker", "run build -- git --version")
	p.has(out, "[排队]")
	if took := time.Since(start); took < 2*time.Second {
		t.Fatalf("没有排队，%v 就跑完了", took)
	}
	p.has(p.yes("", "times"), "排队")
}

func TestHeavyQueueIsFair(t *testing.T) {
	p := setup(t)
	p.conf(func(c *Config) { c.Heavy, c.HeavyOrder = []string{"build"}, [][]string{{"lead"}} })
	p.yes("worker", "run build --seconds 1", "--new", "编译")
	f, err := os.OpenFile(p.path(".desk/data/heavy-0"), os.O_RDWR|os.O_CREATE, 0o644)
	must(err)
	if !tryLock(f) {
		t.Fatal("锁不上")
	}
	// 崩掉的程序留下的号牌不能挡住后面的人
	dead := ".desk/data/queue/00000000000000000001~1~lead.ticket"
	p.put(dead, "")
	old := time.Now().Add(-time.Minute)
	must(os.Chtimes(p.path(dead), old, old))
	var all []*exec.Cmd
	for _, who := range []string{"worker/3", "worker/1", "worker/2", "lead"} {
		cmd := exec.Command(p.path(".desk/"+exeName()), "run", "--as", who, "build", "--", "git", "--version")
		cmd.Dir = p.dir
		must(cmd.Start())
		all = append(all, cmd)
		for i := 0; !strings.Contains(p.yes("", "queue"), who); i++ {
			if i > 50 {
				t.Fatal("没排上：" + who)
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	p.has(p.yes("", "queue"), "1. lead")
	f.Close()
	for _, cmd := range all {
		must(cmd.Wait())
	}
	db, err := openDB(p.path(".desk/data/desk.sqlite3"))
	must(err)
	defer db.Close()
	rows, err := db.Query("select who from run where cmd<>'' order by num")
	must(err)
	defer rows.Close()
	var got []string
	for rows.Next() {
		var who string
		must(rows.Scan(&who))
		got = append(got, who)
	}
	if want := []string{"lead", "worker/3", "worker/1", "worker/2"}; !slices.Equal(got, want) {
		t.Fatalf("先后不对：%v，应该是 %v", got, want)
	}
	p.has(p.yes("", "queue"), "没人在排")
}

func TestGateHoldsUntilOpened(t *testing.T) {
	p := setup(t)
	p.job("图", "design")
	p.job("模", "src", "--gate", "河谷", "--needs", "T1")
	p.yes("worker", "take T1")
	p.yes("worker", "finish T1", report4...)
	p.yes("lead", "accept T1", "看过图，三样一致")
	// 前置完成也不等于放行
	p.no("还没放行", "worker", "take T2")
	p.no("没有轮到", "worker", "take")
	p.no("还没放行", "lead", "send T2")
	p.no("还没放行", "lead", "pick T2", "急着要")
	p.has(p.yes("lead", "next"), "等放行")
	p.no("负责人决定", "worker", "gate 河谷", "--open", "我觉得可以了")
	p.no("没有“别处”", "lead", "gate 别处", "--open", "图和灰模一致")
	p.no("要写清", "lead", "gate 河谷", "--open", "行")
	p.yes("lead", "gate 河谷", "--open", "图、开工单、灰模一致，用户点头")
	p.hasNot(p.yes("lead", "next"), "等放行")
	p.yes("worker", "take T2")
	// 关上以后点名还在做的，不能当成已经停了
	p.has(p.yes("lead", "gate 河谷", "--close", "图要改，先停下"), "T2 在 worker 手上")
	p.yes("worker", "handoff T2", "停了", "--then", "等放行")
	p.no("还没放行", "worker", "take T2")
	p.yes("lead", "gate 河谷", "--drop", "T2")
	p.yes("worker", "take T2")
}

func TestMapPlanWaitsForGate(t *testing.T) {
	p := setup(t, "game")
	out := p.yes("lead", "add", "--file", ".desk/skills/game/plan-maps.json")
	p.has(out, "等前置")
	p.has(p.yes("lead", "gate"), "第一张图：还没放行")
	p.has(p.yes("lead", "next"), "写一页纸的游戏说明")
	p.has(p.yes("", "list", "--q", "地形进引擎"), "env-terrain")
}

func TestSplitKeepsGate(t *testing.T) {
	p := setup(t)
	p.job("大", "src", "--gate", "河谷")
	p.put("parts.json", `[{"title":"小一","accept":"有"},{"title":"小二","accept":"有"}]`)
	p.yes("lead", "split 1 parts.json", "--why", "太大")
	p.no("还没放行", "worker", "take T2", "--scope", "src")
}

func TestLeadMustTidyBeforeNewWork(t *testing.T) {
	p := setup(t)
	p.conf(func(c *Config) { c.RetroEvery, c.NotesLines = 1, 10 })
	for i := 1; i <= 2; i++ {
		p.job(fmt.Sprint(i), "src")
		p.yes("worker", "take")
		p.yes("worker", fmt.Sprintf("finish T%d", i), report4...)
		p.yes("lead", fmt.Sprintf("accept T%d", i), "看过文件，是对的")
	}
	p.no("先整理再派新活", "lead", "add 新的")
	p.yes("worker", "add 别的问题") // 岗位提议和用户直接交代的不受影响
	p.yes("worker", "add 用户要的", "--from-user")
	p.yes("lead", "retro", "--done", "时间花在返工，改了任务单写法")
	p.yes("lead", "add 新的")
	p.put(".desk/notes/all.md", strings.Repeat("- 一条\n", 15))
	p.has(p.yes("lead", "next"), "补充规则太长")
	p.yes("lead", "add 还能派")
	p.put(".desk/notes/all.md", strings.Repeat("长", 2500)) // 挤成一行也算长
	p.no("约 25 行", "lead", "add 不能派")
	p.conf(func(c *Config) { c.NotesLines = 0 })
	p.yes("lead", "add 不管长短")
}

func TestSlowWarning(t *testing.T) {
	p := setup(t)
	op := func(sec string, more ...string) string {
		return p.yes("worker", "run build --seconds "+sec, more...)
	}
	op("100", "--new", "编译")
	for range 3 {
		op("100")
	}
	p.hasNot(op("120"), "慢很多")
	p.has(op("300"), "慢很多")
	p.conf(func(c *Config) { c.Limits["build"] = 90 })
	p.has(op("100"), "超过上限")
}

func TestImprovementNeedsNumbers(t *testing.T) {
	p := setup(t)
	p.no("操作名", "worker", "improve 编译重复跑了好多次 --op build")
	p.yes("worker", "run build --seconds 100 --new 编译")
	p.yes("worker", "improve 编译重复跑，改成只编改过的 --op build")
	p.no("负责人决定", "worker", "try 1")
	p.no("try", "lead", "settle 1 感觉快了 --keep")
	p.yes("lead", "try 1")
	p.no("还没跑过", "lead", "settle 1 感觉快了 --keep")
	p.yes("worker", "run build --seconds 110")
	p.no("没有变快", "lead", "settle 1 感觉快了 --keep")
	p.yes("worker", "run build --seconds 40")
	p.yes("worker", "run build --seconds 40")
	p.has(p.yes("lead", "settle 1 只编改过的 --keep"), "改后 40 秒")
}

func TestRetro(t *testing.T) {
	p := setup(t)
	p.conf(func(c *Config) { c.RetroEvery = 1 })
	p.job("甲", "src")
	p.yes("worker", "take")
	p.yes("worker", "finish 1 --did 做了 --checked 看了 --untested 无 --slow 等编译等了两次 --learned 无")
	p.has(p.yes("lead", "accept 1 逐条看过，都成立"), "该复盘了")
	p.has(p.yes("lead", "retro"), "等编译等了两次")
	p.no("负责人决定", "worker", "retro --done 编译占大头，先改它")
	p.hasNot(p.yes("lead", "retro --done 编译占大头，先改它"), "该复盘了")
}

// ---- 游戏 skill ----

func TestGameSkill(t *testing.T) {
	p := setup(t, "game")
	p.has(p.yes("lead", "start"), "skills/game/SKILL.md")
	p.has(p.yes("lead", "seed"), "T24")
	p.no("已经有任务", "lead", "seed")
	p.has(p.yes("lead", "next"), "T1 ")
	out := p.yes("design-systems", "start")
	p.has(out, "departments/design.md")
	p.has(out, "take T1")
	p.has(p.yes("env-water", "start"), "没有你能领的任务")
	p.hasNot(p.yes("", "doctor"), "有问题")
	heavy := 0
	s, _ := readSkill("skills/game")
	for _, o := range s.Operations {
		if o.Heavy {
			heavy++
		}
	}
	if heavy < 5 || s.About == "" || s.Name != "game" {
		t.Fatalf("skill 没读对：%+v", s)
	}
}

// 手册里的链接都打得开，提到的岗位、命令都存在。
func TestDocs(t *testing.T) {
	p := setup(t, "game")
	home := p.path(".desk")
	known := map[string]bool{"art-source": true}
	for _, m := range regexp.MustCompile(`(?m)^  (\S+)`).FindAllStringSubmatch(p.yes("", "roles"), -1) {
		known[m[1]] = true
	}
	link := regexp.MustCompile(`\]\(([^)#]+)\)`)
	full := regexp.MustCompile(`\.desk/[\w./-]+\.(?:md|json)`)
	bare := regexp.MustCompile(`(?:^|[^\w(/])(\.\./(?:guides|departments|roles)/[\w-]+\.md)`)
	name := regexp.MustCompile(`\b(?:design|eng|env|art|qa)-[a-z]+(?:-[a-z]+)?\b`)
	call := regexp.MustCompile("`desk ([a-z]+)([^`]*)`")
	must(filepath.WalkDir(home, func(f string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() || filepath.Ext(f) != ".md" || strings.HasPrefix(e.Name(), "_FORMAT") {
			return err
		}
		data, _ := os.ReadFile(f)
		text := string(data)
		check := func(path string) {
			if !exists(path) && !strings.Contains(path, "notes") && !strings.HasSuffix(path, "rules.json") {
				t.Errorf("%s 里的 %s 打不开", f, path)
			}
		}
		for _, m := range link.FindAllStringSubmatch(text, -1) {
			if !strings.HasPrefix(m[1], "http") {
				check(filepath.Join(filepath.Dir(f), m[1]))
			}
		}
		for _, m := range full.FindAllString(text, -1) {
			check(p.path(m))
		}
		for _, m := range bare.FindAllStringSubmatch(text, -1) {
			check(filepath.Join(filepath.Dir(f), m[1]))
		}
		for _, m := range name.FindAllString(text, -1) {
			if !known[m] {
				t.Errorf("%s 提到不存在的岗位 %s", f, m)
			}
		}
		for _, m := range call.FindAllStringSubmatch(text, -1) {
			ok := false
			for _, c := range commands {
				if c.name != m[1] {
					continue
				}
				ok = true
				for _, o := range regexp.MustCompile(` --([a-z-]+)`).FindAllStringSubmatch(m[2], -1) {
					if _, has := c.flag(o[1]); !has && o[1] != "as" {
						t.Errorf("%s 里的 %s 没有选项 --%s", f, m[0], o[1])
					}
				}
			}
			if !ok {
				t.Errorf("%s 里的 %s 没有这个命令", f, m[0])
			}
		}
		if strings.Contains(text, "{desk}") || strings.Contains(text, "desk.py") {
			t.Errorf("%s 里有没换掉的旧写法", f)
		}
		return nil
	}))
}

// 经验写给谁，谁才看到。别的对话记下的，下次运行命令时提醒一次。
func TestKnowledgeReachesTheRightRole(t *testing.T) {
	p := setup(t, "game")
	p.yes("eng-ui", "start")
	p.yes("eng-ai", "start")
	p.no("没有 nobody", "eng-server-core", "learn net/tick 步长 每秒20步 --evidence 读过代码 --for nobody")
	p.has(p.yes("eng-server-core", "learn net/tick 步长 每秒20步 --evidence 读过代码 --for eng-ui eng-server-core"), "K1")
	p.has(p.yes("eng-ui", "next"), "每秒20步")
	p.hasNot(p.yes("eng-ui", "next"), "每秒20步") // 只提醒一次
	p.hasNot(p.yes("eng-ai", "next"), "每秒20步")
	p.has(p.yes("eng-ui/2", "start"), "每秒20步") // 新开的对话从头看到
	p.hasNot(p.yes("eng-ai", "start"), "每秒20步")
	p.yes("lead", "learn rule/unit 单位 一律用厘米 --evidence 用户定的")
	p.has(p.yes("eng-ai", "next"), "一律用厘米") // 负责人记的默认给所有人
	p.yes("eng-server-core", "learn dept/log 日志 用编号 --evidence 约定 --for engineering")
	p.has(p.yes("eng-ai", "next"), "用编号")
	p.hasNot(p.yes("design-combat", "start"), "用编号")
	p.yes("eng-ai", "learn ai/sense 感知 半径写在表里 --evidence 读过表 --for design-combat")
	p.has(p.yes("eng-ai/2", "start"), "半径写在表里") // 自己岗位总会带上

	// 更新沿用原来写给谁，作废也会通知
	p.has(p.yes("eng-server-core", "learn net/tick 步长 每秒30步 --evidence 又读了 --update"), "eng-ui")
	p.has(p.yes("eng-ui", "next"), "每秒30步")
	p.has(p.yes("", "recall K1"), "每秒30步") // 旧编号指到最新的
	p.yes("eng-server-core", "recheck net/tick", "已经改成可变步长", "--drop")
	p.has(p.yes("eng-ui", "next"), "作废：步长")
	p.hasNot(p.yes("eng-ui/2", "start"), "每秒30步")
	p.no("没有 net/tick", "eng-ui", "recheck net/tick 代码里还在用")

	// 手册改了，开着的对话会知道
	p.put(".desk/notes/eng-ui.md", "按钮统一用一种\n")
	p.has(p.yes("eng-ui", "next"), "notes/eng-ui.md")
	p.hasNot(p.yes("eng-ui", "next"), "notes/eng-ui.md")
	p.hasNot(p.yes("eng-ai", "next"), "手册有更新")
}

// 文件后来被别的任务改过，相关经验要标出来。交付时要说学到什么，验收的人看得到。
func TestKnowledgeFollowsTheWork(t *testing.T) {
	p := setup(t)
	for _, f := range []string{"src/a.txt", "src/b.txt", "src/a.txt"} {
		p.yes("lead", "add 写文件 --role worker --goal g --accept a --scope "+f)
	}
	p.yes("worker", "take T1")
	p.yes("worker", "learn a/format 格式 每行一个数 --evidence 看过文件 --files src/a.txt")
	p.put("src/a.txt", "2\n")
	p.no("learned", "worker", "finish 1", report4[:8]...)
	p.no("没有 K9", "worker", "finish 1", append(slices.Clone(report4[:8]), "--learned", "K9")...)
	p.yes("worker", "finish 1", append(slices.Clone(report4[:8]), "--learned", "K1")...)
	p.has(p.yes("", "show 1"), "每行一个数")
	p.has(p.yes("worker/2", "start"), "T1 还没验收")
	p.yes("lead", "accept 1", "逐条看过，成立")
	p.hasNot(p.yes("worker/2", "start"), "还没验收")

	p.hasNot(p.yes("worker/2", "take T2"), "有关的经验")
	p.put("src/b.txt", "3\n")
	p.hasNot(p.yes("worker/2", "finish 2", report4...), "你刚改过")
	p.hasNot(p.yes("", "recall 格式"), "先核对") // 改的是别的文件
	p.has(p.yes("worker/3", "take T3"), "有关的经验")
	p.put("src/a.txt", "4\n")
	p.has(p.yes("worker/3", "finish 3", report4...), "你刚改过")
	p.has(p.yes("", "recall 格式"), "T3 改过相关文件")
	p.has(p.yes("lead", "retro"), "可能过时")
	p.yes("worker/3", "recheck K1", "打开文件看过，还是每行一个数")
	p.hasNot(p.yes("", "recall 格式"), "先核对")
	p.hasNot(p.yes("lead", "retro"), "可能过时")
}

// 旧版建的数据，新程序打开时自动升级，记录不丢。
func TestOldDataIsUpgraded(t *testing.T) {
	p := setup(t)
	path := p.path(".desk/data/desk.sqlite3")
	os.Remove(path)
	db, err := openDB(path)
	must(err)
	_, err = db.Exec(schema + "insert into fact(key,title,body,level,who,at) values('old/one','旧经验','还在','confirmed','lead',1);pragma user_version=1")
	must(err)
	db.Close()
	p.has(p.yes("worker", "start"), "旧经验：还在")
	db, err = openDB(path)
	must(err)
	_, err = db.Exec("pragma user_version=99")
	must(err)
	db.Close()
	p.no("太旧", "", "next")
}

func TestHotRules(t *testing.T) {
	p := setup(t, "game")
	for i, c := range []struct {
		name, code string
		bad        bool
	}{
		{"a_hot.rs", "let v = Vec::new();", true}, {"a_hot.rs", "let x = a + b; // Vec::new()", false}, {"a_hot.rs", `let s = "Vec::new()";`, false},
		{"a_hot.rs", `let s = r#"a " Vec::new()"#;`, false}, {"a_hot.rs", `let c = '"'; let v = Vec::new();`, true}, {"a_hot.rs", "fn f<'a>(x: &'a str) { let v = Vec::new(); }", true},
		{"a_hot.rs", "let v = Vec::new(); // hot-ok: 只在第一帧执行", false}, {"a_hot.rs", "let v = Vec::new(); // hot-ok:", true},
		{"a_hot.rs", "// hot-ok: 只在第一帧执行\nlet v = Vec::new();", false},
		{"a_hot.rs", "fn f(x: &'static str) { let v = Vec::new(); }", true}, {"a_hot.rs", "let n = items.len();", false}, {"a_hot.rs", "state.lock().unwrap()", true}, {"a.rs", "let v = Vec::new();", false},
		{"a_hot.go", "b := make([]int, 9)", true}, {"a_hot.go", "p := &Unit{hp: 1}", true}, {"a_hot.go", "ids := []int{1, 2}", true}, {"a_hot.go", "m := map[int]*Unit{}", true},
		{"a_hot.go", "slog.Info(name)", true}, {"a_hot.go", "s := string(b)", true}, {"a_hot.go", "each(func(u int) { hit(u) })", true}, {"a_hot.go", "go send(u)", true}, {"a_hot.go", "w.mu.Lock()", true},
		{"a_hot.go", "func (w *World) Step(dt int) {", false}, {"a_hot.go", "func near(a, b []int) []int {", false}, {"a_hot.go", "var pos [512]Vec", false}, {"a_hot.go", "out = append(out[:0], id)", false},
		{"a_hot.go", "p := &w.units[i]", false}, {"a_hot.go", "v := Vec{1, 2}", false}, {"a_hot.go", "if a&b == 0 {", false}, {"a_hot.go", "for i := range w.units {", false}, {"a_hot.go", "x := `make(` + \"new(\"", false},
		{"a_hot.go", "s := `\\`; b := make([]int, 9)", true},
		{"server/rules/hit.go", "t := time.Now()", true}, {"server/rules/hit.go", "n := rand.IntN(6)", true}, {"server/rules/hit.go", "ch <- 1", true}, {"server/rules/hit.go", "u := make([]int, 3)", false}, {"server/rules/hit.go", "if a < -b {", false},
		{"a_hot.rs", "// cold:begin\nlet v = Vec::new();\n// cold:end", false}, {"b.rs", "// hot:begin\nlet v = vec![1];\n// hot:end", true},
		{"b.rs", "// hot:begin\nlet v = 1;", true},
		{"M.hot.cpp", "auto* A = new FThing();", true}, {"M.hot.cpp", "TArray<int32> Out;", true}, {"M.hot.cpp", "TArray<int32, TInlineAllocator<8>> Out;", false},
		{"M.hot.cpp", "const FVector Next = Position + Velocity * Dt;", false}, {"M.hot.cpp", "GetWorld()->SpawnActor<AThing>(C);", true},
		{"M.hot.cpp", "void Step(const TArray<FVector>& In, float Dt)", false}, {"M.hot.cpp", `auto S = R"x(new A)x";`, false},
		{"m.hot.ts", "const p = new Vec3();", true}, {"m.hot.ts", "for (let i = 0; i < n; i++) { x[i] += v[i]; }", false}, {"m.hot.ts", "const o = {x: 1};", true},
		{"m.hot.ts", "list.map(f)", true}, {"m.ts", "const p = new Vec3();", false},
		{"M.hot.cs", "var v = new Vector3(1, 2, 3);", false}, {"M.hot.cs", "var v = new List<int>();", true}, {"M.hot.cs", "var v = new Vector3(1, 2, 3); var l = new List<int>();", true},
		{"server/rules/hit.rs", "let t = Instant::now();", true}, {"server/host/net.rs", "let t = Instant::now();", false},
		{"server/rules/hit.rs", "let t = Instant::now(); // pure-ok: 只用于日志", false},
	} {
		name := c.name
		if !strings.Contains(name, "/") {
			name = fmt.Sprintf("c%d/%s", i, name)
		}
		p.put(name, c.code+"\n")
		out, code := p.in(p.dir, p.path(".desk/"+exeName()), "lint", name)
		if (code == 2) != c.bad || code == 1 {
			t.Errorf("%s 写 %q 判断错了\n%s", c.name, c.code, out)
		}
	}
	p.yes("lead", "add 移动 --role eng-server-gameplay --accept 能走 --scope move")
	p.yes("eng-server-gameplay", "take")
	p.put("move/m_hot.rs", "fn step() { let v: Vec<u8> = Vec::new(); }\n")
	p.no("m_hot.rs:1", "eng-server-gameplay", "finish 1", report4...)
	p.put("move/m_hot.rs", "fn step(x: &mut f32) { *x += 1.0; }\n")
	p.yes("eng-server-gameplay", "finish 1", report4...)
	p.yes("qa-function", "accept 1 跑过一遍，能走")
}

func TestOverlap(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"src", "src/a.txt", true}, {"src/", "./src", true}, {"src/a", "src/ab", false}, {"src/*.go", "src/a.go", true}, {"src/*.go", "docs", false}, {"src/*.go", "src/a.txt", false},
		{"**/*.md", "src", true}, {".", "src", true}, {NONE, "src", false}, {"src/*/x.go", "src/a/x.go", true}, {"a/*.go", "a/b", true}} {
		if overlap(c.a, c.b) != c.want || overlap(c.b, c.a) != c.want {
			t.Errorf("%s 和 %s 应该是 %v", c.a, c.b, c.want)
		}
	}
}

// ---- 看板 ----

func (p *P) board() string {
	cmd := exec.Command(p.path(".desk/"+exeName()), "serve", "--no-open", "--port", fmt.Sprint(freePort()))
	cmd.Dir = p.dir
	out, err := cmd.StdoutPipe()
	must(err)
	must(cmd.Start())
	p.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	line, _ := bufio.NewReader(out).ReadString('\n')
	url := regexp.MustCompile(`http://[\d.:]+`).FindString(line)
	if url == "" {
		p.Fatal("看板没有打开：" + line)
	}
	return url
}

func call(url string, body any, head ...string) (int, map[string]any) {
	req, _ := http.NewRequest("GET", url, nil)
	if body != nil {
		req, _ = http.NewRequest("POST", url, bytes.NewReader(pretty(body)))
	}
	for i := 0; i < len(head); i += 2 {
		if head[i] == "Host" {
			req.Host = head[i+1]
		} else {
			req.Header.Set(head[i], head[i+1])
		}
	}
	r, err := http.DefaultClient.Do(req)
	must(err)
	defer r.Body.Close()
	out := map[string]any{}
	json.NewDecoder(r.Body).Decode(&out)
	return r.StatusCode, out
}

func TestBoard(t *testing.T) {
	p := setup(t)
	url := p.board()
	do := func(want int, body Row) map[string]any {
		t.Helper()
		code, out := call(url+"/api/do", body, "X-Desk", "1")
		if code != want {
			t.Fatalf("%v 返回 %d：%v", body, code, out)
		}
		return out
	}
	for path, want := range map[string]int{"/": 200, "/app.js": 200, "/style.css": 200, "/main.go": 404, "/../config.json": 404} {
		if code, _ := call(url+path, nil); code != want {
			t.Errorf("%s 返回 %d", path, code)
		}
	}
	do(200, Row{"do": "add", "title": "甲甲", "role": "worker", "accept": "好", "layer": 1, "prio": 1, "needs": []string{}})
	p.has(fmt.Sprint(do(400, Row{"do": "add", "title": "乙乙", "role": "nobody"})), "哪个岗位")
	do(400, Row{"do": "take", "id": "1"})
	do(400, Row{"do": "edit", "id": "1"})
	do(200, Row{"do": "edit", "id": "1", "title": "甲改", "role": "worker", "goal": "", "accept": "好", "layer": 0, "prio": 0})
	_, s := call(url+"/api/state", nil)
	p.has(fmt.Sprint(s["tasks"]), "甲改")
	_, one := call(url+"/api/task?num=1", nil)
	p.has(fmt.Sprint(one["message"]), "take T1 --as worker")
	p.has(fmt.Sprint(one["goal"], one["accept"]), fmt.Sprint(one["goal"]))
	if _, same := call(url+"/api/state?v="+neturl.QueryEscape(fmt.Sprint(s["v"])), nil); same["same"] != true {
		t.Errorf("没改过应该只回 same：%v", same)
	}
	_, hit := call(url+"/api/find?q="+neturl.QueryEscape("甲改"), nil)
	p.has(fmt.Sprint(hit["nums"]), "1")
	_, page := call(url+"/api/facts?page=9", nil)
	if page["page"] != 1.0 || page["total"] != 0.0 {
		t.Errorf("没有经验时应该是空的第一页：%v", page)
	}
	p.yes("lead", "ask 选哪个颜色 --user")
	do(200, Row{"do": "answer", "id": "1", "text": "红"})
	p.has(p.yes("", "asks"), "没有等答复")
	port := url[strings.LastIndex(url, ":")+1:]
	p.has(p.yes("", "serve --no-open --port "+port), "已经开着")
	q := &P{p.T, filepath.Join(p.TempDir(), "另一个")}
	must(os.MkdirAll(q.dir, 0o755))
	q.sh(true, exe, "init")
	q.no("别的项目", "", "serve --no-open --port "+port)
	// 别的网站借浏览器来访问
	bad := Row{"do": "add", "title": "坏坏", "role": "worker"}
	for _, head := range [][]string{{}, {"X-Desk", "1", "Origin", "http://evil.example"}, {"X-Desk", "1", "Host", "evil.example"}} {
		if code, _ := call(url+"/api/do", bad, head...); code != 403 {
			t.Errorf("%v 应该被拒绝，返回 %d", head, code)
		}
	}
	p.hasNot(p.yes("", "list"), "坏坏")
}

func freePort() int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	must(err)
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// 从别的系统搬来时：一批任务带说明，一批资料只在用得上时出现。
func TestMoveInFromAnotherTracker(t *testing.T) {
	p := setup(t)
	p.put("in/tasks.json", `[{"key":"OLD-1","title":"底座","role":"worker","goal":"旧编号 OLD-1","accept":"能跑","note":"上次停在第三步"},
		{"key":"OLD-2","title":"上层","role":"worker","goal":"旧编号 OLD-2","accept":"能跑","needs":["OLD-1"],"scope":["src/up"]}]`)
	p.yes("lead", "add --file in/tasks.json")
	p.has(p.yes("worker", "show T1"), "上次停在第三步")
	p.has(p.yes("worker", "list --q old-2"), "T2")
	one := `{"key":"a/b","title":"甲条","body":"内容甲","evidence":"读过","for":["library"],"files":["src/up/x.txt"]}`
	p.put("in/bad.json", `[`+one+`,{"key":"c/d","title":"乙条","body":"没写依据","for":["library"]}]`)
	p.no("--evidence", "lead", "learn --file in/bad.json")
	p.has(p.yes("", "recall a/b"), "没有查到") // 有一条不合格，前面的也不留
	p.put("in/facts.json", `[`+one+`]`)
	p.has(p.yes("lead", "learn --file in/facts.json"), "1 条")
	p.no("已经有了", "lead", "learn --file in/facts.json")
	p.no("三样", "lead", "learn a/c 只有标题")
	p.hasNot(p.yes("worker", "start"), "内容甲")
	p.has(p.yes("", "recall 内容甲"), "K1")
	p.has(p.yes("worker", "show T2"), "内容甲")
}

func TestWhoIsEditing(t *testing.T) {
	p := setup(t)
	p.job("甲", "src")
	p.has(p.yes("", "who src/a.txt"), "没人在改")
	p.yes("worker", "take T1")
	p.has(p.yes("", "who src/a.txt docs/b.md"), "T1 任务甲（worker）")
	p.has(p.yes("", "who src/a.txt --json"), `"holder":"worker"`)
	p.hasNot(p.yes("", "who docs/b.md --json"), "worker")
}
