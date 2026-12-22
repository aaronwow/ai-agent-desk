package task_test

import (
	"context"
	"strings"
	"testing"

	"gandi.icu/agent-desk/internal/service/project"
	"gandi.icu/agent-desk/internal/service/task"
)

func (d *desk) rules(shared, wide []string) {
	d.t.Helper()
	view, err := project.New().GetProject(d.Owner, d.Project)
	ok(d.t, err)
	ok(d.t, project.New().UpdateProject(d.Owner, d.Project, project.UpdateInput{
		Revision: view.Revision, Settings: &project.Settings{SharedPaths: shared, WidePaths: wide},
	}))
}

// 旧 test_locks.test_server_tasks_run_side_by_side（三个执行者的上限除外）
func TestParallelTasksShareRegistrationFile(t *testing.T) {
	d := newDesk(t)
	d.rules([]string{"UE/Server/Runtime/src/store.rs"}, nil)
	a, _ := d.Agent("a")
	b, _ := d.Agent("b")
	c, _ := d.Agent("c")
	d.add("S-1", "S-2", "S-3")
	src := "UE/Server/Runtime/src/"
	_, err := d.claim(a, "S-1", 1, src+"mail.rs", src+"store.rs")
	ok(t, err)
	_, err = d.claim(b, "S-2", 1, src+"pet.rs", src+"store.rs")
	ok(t, err)
	_, err = d.claim(c, "S-3", 1, src+"MAIL.rs")
	refused(t, err, "资源已被占用")
	_, err = d.claim(c, "S-3", 1, src+"duel.rs")
	ok(t, err)
	hit, err := d.svc.ListLocks(a, d.Project, []string{src + "pet.rs", src + "store.rs"})
	ok(t, err)
	same(t, "占用者数量", len(hit), 1)
	same(t, "占用者", hit[0].Key, "S-2")
	all, _ := d.svc.ListLocks(a, d.Project, nil)
	same(t, "在手", len(all), 3)
}

// 旧 test_locks.test_wide_scope_needs_a_mark
func TestWideScopeNeedsMark(t *testing.T) {
	d := newDesk(t)
	d.rules(nil, []string{"UE/Server/Runtime"})
	a, _ := d.Agent("a")
	b, _ := d.Agent("b")
	d.add("S-1", "S-2")
	for _, wide := range []string{"ue/server/runtime", "src", "docs/guide/", `docs\guide\`} {
		_, err := d.claim(a, "S-1", 1, wide)
		refused(t, err, "范围过大")
	}
	_, err := d.claim(a, "S-1", 1, "!UE/Server/Runtime")
	ok(t, err)
	_, err = d.claim(b, "S-2", 1, "UE/Server/Runtime/src/pet.rs")
	refused(t, err, "资源已被占用")
}

// 旧 test_locks.test_rescope
func TestAdjustLocks(t *testing.T) {
	d := newDesk(t)
	a, _ := d.Agent("a")
	b, _ := d.Agent("b")
	d.add("S-1", "S-2")
	_, err := d.claim(a, "S-1", 1, "src/mail.rs", "src/post.rs")
	ok(t, err)
	adjust := func(who context.Context, revision int, add, drop []string) (*task.Result, error) {
		return d.svc.AdjustLocks(who, d.Project, task.AdjustLocksInput{Target: at("S-1", revision), ClaimID: d.claims["S-1"], Add: add, Drop: drop})
	}
	out, err := adjust(a, 2, []string{"src/book.rs"}, []string{"src/mail.rs"})
	ok(t, err)
	same(t, "修订", out.Revision, 3)
	same(t, "占用", strings.Join(out.Resources, " "), "file:src/book.rs file:src/post.rs")
	_, err = d.claim(b, "S-2", 1, "src/mail.rs")
	ok(t, err)
	_, err = adjust(a, 3, []string{"src/mail.rs"}, nil)
	refused(t, err, "资源已被占用")
	_, err = adjust(b, 3, []string{"src/x.rs"}, nil)
	refused(t, err, "领取编号已作废")
	_, err = adjust(a, 3, nil, []string{"src/none.rs"})
	refused(t, err, "不在当前占用范围")
	_, err = adjust(a, 3, nil, []string{"src/book.rs", "src/post.rs"})
	refused(t, err, "至少保留一项")
	// 自己已占的目录里可以再加文件，不会和自己冲突。
	_, err = adjust(a, 3, []string{"!src/post.rs/deep"}, nil)
	ok(t, err)
	same(t, "阶段", d.get("S-1").Stage, "running")
}

// 旧 test_shared_doc 中的领取部分
func TestSharedDocuments(t *testing.T) {
	d := newDesk(t)
	d.rules([]string{"**/*.md", "!**/AGENTS.md", "!UE/Server/**"}, nil)
	a, _ := d.Agent("a")
	b, _ := d.Agent("b")
	c, _ := d.Agent("c")
	d.add("A-1", "B-1", "C-1")
	_, err := d.claim(a, "A-1", 1, "!UE")
	ok(t, err)
	for _, path := range []string{"UE/AGENTS.MD", "UE/Server/README.md", "UE/code.py", "!UE/Progress"} {
		_, err = d.claim(b, "B-1", 1, path)
		refused(t, err, "资源已被占用")
	}
	_, err = d.claim(b, "B-1", 1, "UE/notes.MD")
	ok(t, err)
	_, err = d.claim(c, "C-1", 1, "UE/notes.md", "UE/code.py")
	refused(t, err, "资源已被占用")
	_, err = d.claim(c, "C-1", 1, "ue/notes.md")
	ok(t, err)
}

func TestTypedResources(t *testing.T) {
	d := newDesk(t)
	a, _ := d.Agent("a")
	b, _ := d.Agent("b")
	d.add("A-1", "B-1")
	for _, bad := range []string{"../x/y", "a//b", "a/./b", "C:/x/y", "a/b. ", "/etc/passwd", "file:", "Theme:x"} {
		_, err := d.claim(a, "A-1", 1, bad)
		if err == nil {
			t.Fatalf("应当拒绝 %q", bad)
		}
	}
	_, err := d.claim(a, "A-1", 1, "theme:staging", "page:pricing")
	ok(t, err)
	_, err = d.claim(b, "B-1", 1, "theme:staging")
	refused(t, err, "资源已被占用 theme:staging")
	// 只有文件看父子关系，也不会把前缀相同的名称当成父目录。
	_, err = d.claim(b, "B-1", 1, "theme:staging/x", "page:pricing-2", "theme/staging")
	ok(t, err)
}

func TestLeaseExpiry(t *testing.T) {
	d := newDesk(t)
	a, _ := d.Agent("a")
	b, _ := d.Agent("b")
	d.add("A-1", "B-1")
	_, err := d.claim(a, "A-1", 1, "x/y")
	ok(t, err)
	age := func(minutes int) {
		d.exec(`UPDATE claim SET lease_until = now() - ? * interval '1 minute' WHERE project_id = ? AND ended_at IS NULL`, minutes, d.Project)
	}
	expired := func() (n int) {
		for _, event := range d.get("A-1").Events {
			if event.Action == "lease_expired" {
				n++
			}
		}
		return n
	}
	age(1)
	for range 2 {
		ok(t, d.svc.SweepLeases(d.Owner))
	}
	same(t, "只提醒一次", expired(), 1)
	_, err = d.claim(b, "B-1", 1, "x/y")
	refused(t, err, "资源已被占用")
	same(t, "页面标出到期", d.get("A-1").IsOverdue, true)
	// 持有者回来继续工作即续期，之后再到期会重新提醒。
	_, err = d.svc.CheckpointTask(a, d.Project, d.note("A-1", 2))
	ok(t, err)
	same(t, "已续期", d.get("A-1").IsOverdue, false)
	age(1)
	ok(t, d.svc.RenewLease(b, d.Project, "A-1"))
	same(t, "别人不能代为续期", d.get("A-1").IsOverdue, true)
	ok(t, d.svc.RenewLease(a, d.Project, "A-1"))
	same(t, "本人续期", d.get("A-1").IsOverdue, false)

	force := task.ForceReleaseInput{Target: at("A-1", 3), Reason: "失联"}
	_, err = d.svc.ForceRelease(b, d.Project, force)
	refused(t, err, "没有权限")
	_, err = d.svc.ForceRelease(d.Owner, d.Project, force)
	ok(t, err)
	_, err = d.svc.CheckpointTask(a, d.Project, d.note("A-1", 4))
	refused(t, err, "领取编号已作废")
	_, err = d.claim(b, "B-1", 1, "x/y")
	ok(t, err)
}

func TestLeaseAutoRelease(t *testing.T) {
	d := newDesk(t)
	a, _ := d.Agent("a")
	d.add("A-1")
	grace := 30
	ok(t, project.New().UpdateProject(d.Owner, d.Project, project.UpdateInput{Revision: 1, ReleaseAfterMinutes: &grace}))
	_, err := d.claim(a, "A-1", 1, "x/y")
	ok(t, err)
	d.exec(`UPDATE claim SET lease_until = now() - interval '40 minutes' WHERE project_id = ?`, d.Project)
	ok(t, d.svc.SweepLeases(d.Owner))
	same(t, "先提醒", d.get("A-1").Stage, "running")
	ok(t, d.svc.SweepLeases(d.Owner))
	same(t, "再收回", d.get("A-1").Stage, "stopped")
	same(t, "资源已释放", len(d.get("A-1").Resources), 0)
}
