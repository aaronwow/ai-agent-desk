package task_test

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"gandi.icu/agent-desk/internal/service/task"
)

// together 让所有动作同时起跑，返回成功的个数和错误。
func together(actions ...func() error) (succeeded int, failures []error) {
	var (
		start   = make(chan struct{})
		wait    sync.WaitGroup
		mutex   sync.Mutex
		collect = func(err error) {
			mutex.Lock()
			defer mutex.Unlock()
			if err == nil {
				succeeded++
			} else {
				failures = append(failures, err)
			}
		}
	)
	for _, action := range actions {
		wait.Go(func() {
			<-start
			collect(action())
		})
	}
	close(start)
	wait.Wait()
	return succeeded, failures
}

// 旧 test_tasks.test_race：同时领取同一任务只有一个成功。
func TestRaceSameTask(t *testing.T) {
	d := newDesk(t)
	const rounds, agents = 15, 8
	who := make([]context.Context, agents)
	for i := range who {
		who[i], _ = d.Agent(fmt.Sprintf("agent-%d", i))
	}
	for round := range rounds {
		key := fmt.Sprintf("R-%d", round)
		d.add(key)
		var actions []func() error
		for i, ctx := range who {
			actions = append(actions, func() error {
				// 各自占用不同的文件，冲突只来自任务本身。
				_, err := d.svc.ClaimTask(ctx, d.Project, task.ClaimInput{Target: at(key, 1), Resources: []string{fmt.Sprintf("r%d/a%d", round, i)}})
				return err
			})
		}
		won, failures := together(actions...)
		same(t, "成功数", won, 1)
		for _, err := range failures {
			refused(t, err, "已被修改")
		}
	}
}

// 不同任务抢同一资源或父子目录，只有一个成功。
func TestRaceConflictingResources(t *testing.T) {
	d := newDesk(t)
	first, _ := d.Agent("first")
	second, _ := d.Agent("second")
	third, _ := d.Agent("third")
	for round, resources := range [][3]string{
		{"theme:staging", "theme:staging", "theme:staging"},
		{"src/a.go", "SRC/A.go", `src\a.go`},
		{"!lib", "lib/x/y.go", "!lib/x"},
		{"!lib2", "lib2/x/y.go", "!lib2/x"},
		{"page:pricing", "page:pricing", "page:pricing"},
	} {
		var actions []func() error
		for i, ctx := range []context.Context{first, second, third} {
			key := fmt.Sprintf("X-%d-%d", round, i)
			d.add(key)
			actions = append(actions, func() error {
				_, err := d.svc.ClaimTask(ctx, d.Project, task.ClaimInput{Target: at(key, 1), Resources: []string{resources[i]}})
				return err
			})
		}
		won, failures := together(actions...)
		same(t, fmt.Sprintf("%v 成功数", resources), won, 1)
		for _, err := range failures {
			refused(t, err, "资源已被占用")
		}
	}
}

// 同一请求并发重试只执行一次，两边得到同一个领取编号。
func TestRaceRetry(t *testing.T) {
	d := newDesk(t)
	first, _ := d.Agent("first")
	d.add("A-1")
	ids := make([]string, 6)
	var actions []func() error
	for i := range ids {
		actions = append(actions, func() error {
			out, err := d.svc.ClaimTask(first, d.Project, task.ClaimInput{Target: at("A-1", 1), Resources: []string{"a/b"}})
			if err == nil {
				ids[i] = out.ClaimID
			}
			return err
		})
	}
	won, failures := together(actions...)
	if won != len(ids) {
		t.Fatal(failures)
	}
	for _, id := range ids {
		same(t, "领取编号", id, ids[0])
	}
}

// 事件序号在并发写入下连续，没有空号，页面据此补齐。
func TestRaceEventSequence(t *testing.T) {
	d := newDesk(t)
	var actions []func() error
	for i := range 30 {
		actions = append(actions, func() error {
			_, err := d.svc.CreateTask(d.Owner, d.Project, task.CreateTaskInput{NewTask: task.NewTask{Title: fmt.Sprint("并发 ", i)}})
			return err
		})
	}
	won, failures := together(actions...)
	if won != 30 {
		t.Fatal(failures)
	}
	events, err := d.svc.EventsAfter(d.Owner, d.Project, 0, 500)
	ok(t, err)
	same(t, "事件数", len(events), 30)
	for i, event := range events {
		same(t, "序号", event.Seq, int64(i+1))
		same(t, "编号按顺序", event.TaskKey, fmt.Sprintf("%s-%d", d.Key, i+1))
	}
}

// 即使绕过 service，数据库也不允许同一任务有两个有效领取，事件不能改写。
func TestDatabaseBackstop(t *testing.T) {
	d := newDesk(t)
	first, _ := d.Agent("first")
	d.add("A-1")
	_, err := d.claim(first, "A-1", 1, "theme:staging")
	ok(t, err)
	err = d.inScope(d.Project, func(ctx context.Context) error {
		_, err := g.DB().Exec(ctx, `INSERT INTO claim (project_id, task_id, batch, holder, lease_until)
			SELECT project_id, task_id, 99, 'agent:1', now() FROM claim WHERE project_id = ?`, d.Project)
		return err
	})
	refused(t, err, "claim_active_uq")
	err = d.inScope(d.Project, func(ctx context.Context) error {
		_, err := g.DB().Exec(ctx, `UPDATE event SET detail = '改写' WHERE project_id = ?`, d.Project)
		return err
	})
	refused(t, err, "append-only")
}
