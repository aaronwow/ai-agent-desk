package store

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

const a, b, c, user = "ai-a", "ai-b", "ai-c", "me"

type desk struct {
	*testing.T
	s   *Store
	dir string
}

func ptr[T any](v T) *T { return &v }

func setup(t *testing.T) desk {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s, err := Open(filepath.Join(dir, "数据 #1", "desk.sqlite3"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	d := desk{t, s, filepath.ToSlash(dir)}
	for _, name := range []string{"shop", "game"} {
		if err := os.MkdirAll(filepath.Join(dir, name, "src"), 0o755); err != nil {
			t.Fatal(err)
		}
		d.ok(func(t *Tx) {
			t.AddProject(user, name, name)
			t.EditProject(user, name, ProjectEdit{Root: ptr(d.dir + "/" + name), Shared: &[]string{"*.md"}})
		})
	}
	return d
}

func (d desk) ok(fn func(*Tx)) {
	d.Helper()
	if err := d.s.Write(fn); err != nil {
		d.Fatal(err)
	}
}

// no 要求被拒绝，而且没有留下任何改动。
func (d desk) no(message string, fn func(*Tx)) {
	d.Helper()
	before := d.dump()
	err := d.s.Write(fn)
	var refused Refused
	if !errors.As(err, &refused) || !strings.Contains(err.Error(), message) {
		d.Fatalf("应因“%s”被拒绝，实际 %v", message, err)
	}
	if after := d.dump(); after != before {
		d.Fatalf("被拒绝后留下了改动\n%s\n%s", before, after)
	}
}

func (d desk) dump() string {
	out := ""
	d.ok(func(t *Tx) {
		for _, k := range t.tasks("order by t.id") {
			out += encode(t.Detail(k.ID))
		}
		out += encode(t.Projects()) + encode(t.Version())
	})
	return out
}

func (d desk) add(project string, need ...string) string {
	d.Helper()
	var id string
	d.ok(func(t *Tx) {
		id = t.Create(user, project, TaskEdit{Title: ptr("任务"), Acceptance: ptr("能用"), Need: need}).ID
	})
	return id
}

func (d desk) task(id string) (out Detail) {
	d.Helper()
	d.ok(func(t *Tx) { out = t.Detail(id) })
	return
}

func (d desk) claim(who, id string, files ...string) {
	d.Helper()
	d.ok(func(t *Tx) { t.Claim(who, id, files, len(files) == 0) })
}

func (d desk) finish(who, id string) (rev int) {
	d.Helper()
	d.ok(func(t *Tx) { rev = t.Finish(who, id, "好了", []string{"x"}).Revision })
	return
}

func TestClaimFinishAccept(t *testing.T) {
	d := setup(t)
	id := d.add("SHOP")
	d.claim(a, id, "src/a.js")
	d.no("不能领取", func(t *Tx) { t.Claim(b, id, []string{"src/b.js"}, false) })
	d.no("不在你手上", func(t *Tx) { t.Progress(b, id, "抢着写", "", nil) })
	d.ok(func(t *Tx) { t.Progress(a, id, "一半", "继续", nil) })
	d.no("evidence", func(t *Tx) { t.Finish(a, id, "好了", []string{" "}) })
	rev := d.finish(a, id)
	if k := d.task(id); len(k.Files) != 0 || k.Status != "review" {
		t.Fatal(k)
	}
	d.no("自己的交付", func(t *Tx) { t.Review(a, id, rev, "没问题", true) })
	d.no("已被改过", func(t *Tx) { t.Review(b, id, rev-1, "没问题", true) })
	d.no("请带上 rev", func(t *Tx) { t.Review(b, id, 0, "没问题", true) })
	d.no("内容不能为空", func(t *Tx) { t.Review(b, id, rev, " ", true) })
	d.ok(func(t *Tx) { t.Review(b, id, rev, "核对过", true) })
	if k := d.task(id); k.Status != "done" || len(k.Notes) != 3 {
		t.Fatal(k)
	}
}

func TestReturnThenRedo(t *testing.T) {
	d := setup(t)
	id := d.add("SHOP")
	d.claim(a, id, "src/a.js")
	rev := d.finish(a, id)
	d.ok(func(t *Tx) { t.Review(user, id, rev, "缺手机版", false) })
	d.claim(c, id, "src/a.js")
	d.no("不在你手上", func(t *Tx) { t.Finish(a, id, "迟到", []string{"x"}) })
}

func TestAcceptanceIsProtected(t *testing.T) {
	d := setup(t)
	id := d.add("SHOP")
	d.ok(func(t *Tx) { t.Edit(user, id, 1, TaskEdit{Acceptance: ptr("")}) })
	d.claim(a, id)
	d.no("验收条件", func(t *Tx) { t.Finish(a, id, "好了", []string{"x"}) })
	d.ok(func(t *Tx) { t.Edit(a, id, 3, TaskEdit{Acceptance: ptr("手机上能看")}) })
	d.no("不能改已有的验收条件", func(t *Tx) { t.Edit(a, id, 4, TaskEdit{Acceptance: ptr("随便")}) })
	rev := d.finish(a, id)
	d.no("正在等验收", func(t *Tx) { t.Edit(user, id, rev, TaskEdit{Body: ptr("新要求")}) })
	d.ok(func(t *Tx) { t.Edit(user, id, rev, TaskEdit{Priority: ptr(0)}) })
}

func TestHandoffBlockRelease(t *testing.T) {
	d := setup(t)
	id := d.add("SHOP")
	d.claim(a, id, "src/a.js")
	d.no("next", func(t *Tx) { t.Handoff(a, id, "一半", " ", false) })
	d.ok(func(t *Tx) { t.Handoff(a, id, "一半", "等素材", true) })
	if d.task(id).Lane != "blocked" {
		t.Fatal("没有卡住")
	}
	d.claim(b, id, "src/a.js")
	d.ok(func(t *Tx) { t.Release(user, id, "对话关了") })
	d.no("不在你手上", func(t *Tx) { t.Progress(b, id, "迟到", "", nil) })
	d.claim(c, id, "src/a.js")
}

func TestPauseAndStale(t *testing.T) {
	d := setup(t)
	id := d.add("SHOP")
	d.ok(func(t *Tx) { t.Pause(user, id, "等预算") })
	d.no("已暂停", func(t *Tx) { t.Claim(a, id, nil, true) })
	d.ok(func(t *Tx) { t.Resume(user, id) })
	d.claim(a, id)
	d.no("没人在做", func(t *Tx) { t.Pause(user, id, "停") })
	d.ok(func(t *Tx) { t.exec("update task set touched='2026-01-01T00:00:00+00:00'") })
	if !d.task(id).Stale {
		t.Fatal("没有标出很久没动静")
	}
}

func TestNeedsAcrossProjects(t *testing.T) {
	d := setup(t)
	first := d.add("GAME")
	second := d.add("SHOP", first)
	if d.task(second).Lane != "waiting" || d.task(first).Lane != "ready" {
		t.Fatal("分类不对")
	}
	d.no("前置还没完成", func(t *Tx) { t.Claim(a, second, nil, true) })
	d.no("互相等待", func(t *Tx) { t.Edit(a, first, 1, TaskEdit{Need: []string{second}}) })
	d.claim(a, first)
	rev := d.finish(a, first)
	d.ok(func(t *Tx) {
		if _, ready := t.Review(b, first, rev, "核对过", true); !reflect.DeepEqual(ready, []string{second}) {
			d.Error(ready)
		}
	})
	d.claim(a, second)
}

func TestCloseMergeReopen(t *testing.T) {
	d := setup(t)
	old, target := d.add("SHOP"), d.add("SHOP")
	follower := d.add("SHOP", old)
	loop := d.add("SHOP", follower)
	other := d.add("GAME")
	d.no("还有任务在等它", func(t *Tx) { t.CloseTask(a, old, 1, "重复", "") })
	d.no("同一 project", func(t *Tx) { t.CloseTask(a, old, 1, "重复", other) })
	d.no("互相等待", func(t *Tx) { t.CloseTask(a, old, 1, "重复", loop) })
	d.ok(func(t *Tx) { t.CloseTask(a, old, 1, "重复", target) })
	if n := d.task(follower).Needs; len(n) != 1 || n[0].ID != target {
		t.Fatal(n)
	}
	d.no("不能领取", func(t *Tx) { t.Claim(a, old, nil, true) })
	d.ok(func(t *Tx) { t.Reopen(a, old, 2, "其实不一样") })
	if k := d.task(old); k.Status != "todo" || k.MergedInto != "" {
		t.Fatal(k)
	}
}

func TestOverlap(t *testing.T) {
	d := setup(t)
	x, y := d.add("SHOP"), d.add("SHOP")
	cases := []struct {
		first, second string
		both          bool
	}{
		{"src/a.js", "src/b.js", true}, {"src/a.js", `SRC\A.js`, false}, {"src/a.js", d.dir + "/shop/src/a.js", false},
		{"src/a.js", ".claude/worktrees/x1/src/a.js", false}, {"!src", "src/a.js", false}, {"src/a.js", "!src", false},
		{"!src", "!src/deep", false}, {"!src", "src2/a.js", true}, {"src/a", "src/a.js", true}, {"readme.md", "README.md", true},
		{"!src", "src/readme.md", true}, {"src/readme.md", "!src", true}, {"theme:staging", "theme:Staging", false}, {"theme:staging", "theme:live", true},
	}
	for _, k := range cases {
		d.claim(a, x, k.first)
		claim := func(t *Tx) { t.Claim(b, y, []string{k.second}, false) }
		if k.both {
			d.ok(claim)
			d.ok(func(t *Tx) { t.Handoff(b, y, "停", "无", false) })
		} else {
			d.no("文件被占用", claim)
		}
		d.ok(func(t *Tx) { t.Handoff(a, x, "停", "无", false) })
	}
}

func TestBadPaths(t *testing.T) {
	d := setup(t)
	id := d.add("SHOP")
	for value, why := range map[string]string{"src": "是目录", "new/": "是目录", "../x": "无效", "src/*.js": "通配符", "!": "不能为空",
		".": "整个 project", "!.": "整个 project", d.dir + "/shop": "整个 project", d.dir + "/game/x": "不在 SHOP", "C:x": "无效"} {
		d.no(why, func(t *Tx) { t.Claim(a, id, []string{value}, false) })
	}
	d.no("nofiles", func(t *Tx) { t.Claim(a, id, nil, false) })
	d.no("nofiles", func(t *Tx) { t.Claim(a, id, []string{"x"}, true) })
}

func TestAdjust(t *testing.T) {
	d := setup(t)
	x, y := d.add("SHOP"), d.add("SHOP")
	d.claim(a, x, "src/a.js", "!src/lib")
	d.claim(b, y, "src/b.js")
	d.no("被占用", func(t *Tx) { t.Adjust(a, x, []string{"src/b.js"}, nil) })
	d.no("没有占用", func(t *Tx) { t.Adjust(a, x, nil, []string{"src/b.js"}) })
	d.no("不在你手上", func(t *Tx) { t.Adjust(b, x, []string{"src/c.js"}, nil) })
	d.ok(func(t *Tx) { t.Adjust(a, x, []string{"src/c.js", "theme:live"}, []string{"src/a.js", "!src/lib"}) })
	if f := d.task(x).Files; !reflect.DeepEqual(f, []string{"src/c.js", "theme:live"}) {
		t.Fatal(f)
	}
	d.ok(func(t *Tx) { t.Adjust(a, x, nil, []string{"theme:live"}) })
	d.ok(func(t *Tx) { t.Adjust(b, y, []string{"src/a.js", "theme:live"}, nil) })
}

func TestProjectsAreSeparate(t *testing.T) {
	d := setup(t)
	x, y := d.add("SHOP"), d.add("GAME")
	if x != "SHOP-1" || y != "GAME-1" {
		t.Fatal(x, y)
	}
	d.claim(a, x, "src/a.js", "theme:x")
	d.claim(b, y, "src/a.js", "theme:x")
	d.ok(func(t *Tx) {
		if k := t.Board("SHOP"); len(k) != 1 || k[0].ID != x {
			d.Error(k)
		}
		if h := t.Holdings(t.Project("SHOP")); len(h) != 2 || h[0].Task != x {
			d.Error(h)
		}
		if len(t.Search("任务", "SHOP")) != 1 || len(t.Search("任务", "")) != 2 {
			d.Error("搜索范围不对")
		}
	})
}

func TestRoots(t *testing.T) {
	d := setup(t)
	d.no("重叠", func(t *Tx) {
		t.AddProject(user, "SUB", "子目录")
		t.EditProject(user, "SUB", ProjectEdit{Root: ptr(d.dir + "/shop/src")})
	})
	d.no("重叠", func(t *Tx) { t.EditProject(user, "GAME", ProjectEdit{Root: ptr(d.dir)}) })
	d.no("完整路径", func(t *Tx) { t.EditProject(user, "GAME", ProjectEdit{Root: ptr("shop")}) })
	d.no("不存在", func(t *Tx) { t.EditProject(user, "GAME", ProjectEdit{Root: ptr(d.dir + "/none")}) })
	if inside("/a/shop2", "/a/shop") || !inside("/a/Shop/x", "/a/shop") {
		t.Fatal("文件夹判断不对")
	}
	if runtime.GOOS == "windows" {
		bash := "/" + strings.ToLower(d.dir[:1]) + d.dir[2:]
		d.ok(func(t *Tx) { t.EditProject(user, "SHOP", ProjectEdit{Root: ptr(bash + "/shop")}) })
		id := d.add("SHOP")
		d.claim(a, id, bash+"/shop/src/a.js")
		if f := d.task(id).Files; f[0] != "src/a.js" {
			t.Fatal(f)
		}
	}
}

func TestArchive(t *testing.T) {
	d := setup(t)
	id := d.add("SHOP")
	d.claim(a, id)
	d.no("还有进行中", func(t *Tx) { t.ArchiveProject(user, "SHOP") })
	d.ok(func(t *Tx) { t.Handoff(a, id, "停", "无", false) })
	d.ok(func(t *Tx) { t.ArchiveProject(user, "SHOP") })
	d.no("已归档", func(t *Tx) { t.Claim(a, id, nil, true) })
	d.ok(func(t *Tx) { t.RestoreProject(user, "SHOP") })
	d.claim(a, id)
}

func TestAsks(t *testing.T) {
	d := setup(t)
	id := d.add("SHOP")
	var n int64
	d.no("不属于", func(t *Tx) { t.AddAsk(a, "GAME", "选", "因为", id) })
	d.ok(func(t *Tx) { n = t.AddAsk(a, "SHOP", "选颜色", "两版都好了", id) })
	d.ok(func(t *Tx) { t.Answer(user, n, "蓝色") })
	if notes := d.task(id).Notes; len(notes) != 1 || notes[0].Done != "选颜色：蓝色" {
		t.Fatal(notes)
	}
	d.no("已经处理过", func(t *Tx) { t.Answer(user, n, "红色") })
	d.ok(func(t *Tx) { n = t.AddAsk(a, "SHOP", "买域名", "上线要用", "") })
	d.ok(func(t *Tx) { t.Answer(user, n, "买了") })
	d.ok(func(t *Tx) {
		if len(t.Asks("")) != 0 || len(t.Answers("SHOP")) != 1 || len(t.Answers("GAME")) != 0 {
			d.Error("答复显示不对")
		}
	})
}

func TestEventsArePermanent(t *testing.T) {
	d := setup(t)
	for _, q := range []string{"delete from event", "update event set actor='x'"} {
		if err := d.s.Write(func(t *Tx) { t.exec(q) }); err == nil || !strings.Contains(err.Error(), "只增不改") {
			t.Fatal(err)
		}
	}
}

func TestReopenBackupAndForeignFile(t *testing.T) {
	d := setup(t)
	d.add("SHOP")
	copied := filepath.Join(d.dir, "copy.sqlite3")
	if err := d.s.Backup(copied); err != nil {
		t.Fatal(err)
	}
	if d.s.Backup(copied) == nil {
		t.Fatal("覆盖了已有的备份")
	}
	s, err := Open(copied)
	if err != nil {
		t.Fatal(err)
	}
	s.Read(func(t *Tx) {
		if len(t.Board("")) != 1 {
			d.Error("备份不完整")
		}
	})
	s.Close()
	other := filepath.Join(d.dir, "other.sqlite3")
	raw, _ := sql.Open("sqlite", other)
	if _, err := raw.Exec("create table x(a)"); err != nil {
		t.Fatal(err)
	}
	raw.Close()
	if _, err := Open(other); err == nil || !strings.Contains(err.Error(), "不是 AgentDesk") {
		t.Fatal(err)
	}
}
