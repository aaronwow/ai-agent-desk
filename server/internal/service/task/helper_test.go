package task_test

import (
	"context"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"gandi.icu/agent-desk/internal/model/entity"
	"gandi.icu/agent-desk/internal/service/projectdb"
	"gandi.icu/agent-desk/internal/service/task"
	"gandi.icu/agent-desk/internal/testutil"
)

// desk 用旧系统测试的说法描述步骤：谁，对哪个任务，凭哪个修订，做什么。
type desk struct {
	*testutil.World
	t      *testing.T
	svc    *task.Service
	claims map[string]string // 任务 -> 最近的领取编号
}

func newDesk(t *testing.T) *desk {
	t.Helper()
	return &desk{World: testutil.NewWorld(t), t: t, svc: task.New(), claims: map[string]string{}}
}

func (d *desk) add(keys ...string) {
	d.t.Helper()
	for _, key := range keys {
		in := task.CreateTaskInput{NewTask: task.NewTask{Key: key, Title: "共同背包刷新" + key, Goal: "entry", Acceptance: []string{"verify " + key}}}
		if _, err := d.svc.CreateTask(d.Owner, d.Project, in); err != nil {
			d.t.Fatal(err)
		}
	}
}

func at(key string, revision int) task.Target { return task.Target{Key: key, Revision: revision} }

func (d *desk) claim(who context.Context, key string, revision int, resources ...string) (*task.Result, error) {
	out, err := d.svc.ClaimTask(who, d.Project, task.ClaimInput{Target: at(key, revision), Resources: resources})
	if err == nil {
		d.claims[key] = out.ClaimID
	}
	return out, err
}

func (d *desk) note(key string, revision int) task.NoteInput {
	return task.NoteInput{Target: at(key, revision), ClaimID: d.claims[key], Done: "核对", Why: "契约", Version: "32", Blocked: "无",
		Next: "复核", Evidence: []task.Evidence{{Ref: "docs/a.md", Purpose: "接入"}}}
}

func (d *desk) finish(who context.Context, key string, revision int) error {
	_, err := d.svc.FinishTask(who, d.Project, d.note(key, revision))
	return err
}

func (d *desk) accept(who context.Context, key string, revision int) error {
	_, err := d.svc.AcceptTask(who, d.Project, task.ReviewInput{Target: at(key, revision), Reason: "核实"})
	return err
}

func (d *desk) require(who context.Context, key string, revision int, other string) error {
	_, err := d.svc.LinkTasks(who, d.Project, task.LinkInput{Target: at(key, revision), Other: other, Kind: "requires"})
	return err
}

func (d *desk) get(key string) *task.Detail {
	d.t.Helper()
	out, err := d.svc.GetTask(d.Owner, d.Project, key)
	if err != nil {
		d.t.Fatal(err)
	}
	return out
}

func (d *desk) exec(sql string, args ...any) {
	d.t.Helper()
	d.scoped(func(ctx context.Context) error {
		_, err := g.DB().Exec(ctx, sql, args...)
		return err
	})
}

func (d *desk) scoped(fn func(ctx context.Context) error) {
	d.t.Helper()
	if err := d.inScope(d.Project, fn); err != nil {
		d.t.Fatal(err)
	}
}

func (d *desk) inScope(projectID int64, fn func(ctx context.Context) error) error {
	return projectdb.Write(context.Background(), projectID, func(ctx context.Context, _ *entity.Project) error { return fn(ctx) })
}

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("应当成功：%v", err)
	}
}

// refused 检查被拒绝，并且理由符合预期，避免因为别的错误而误判通过。
func refused(t *testing.T, err error, reason string) {
	t.Helper()
	if err == nil {
		t.Fatalf("应当被拒绝（%s）", reason)
	}
	if !strings.Contains(err.Error(), reason) {
		t.Fatalf("拒绝理由应含“%s”，实际：%v", reason, err)
	}
}

func same[T comparable](t *testing.T, name string, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("%s 为 %v，应为 %v", name, got, want)
	}
}

func keysOf(rows []task.Row) string {
	out := make([]string, len(rows))
	for i, row := range rows {
		out[i] = row.Key
	}
	return strings.Join(out, " ")
}
