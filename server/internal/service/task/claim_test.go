package task_test

import (
	"strings"
	"testing"

	"gandi.icu/agent-desk/internal/service/access"
	"gandi.icu/agent-desk/internal/service/task"
)

// 旧 test_tasks.test_direct
func TestDirectClaim(t *testing.T) {
	d := newDesk(t)
	first, _ := d.Agent("first")
	second, _ := d.Agent("second")
	third, _ := d.Agent("third")
	d.add("MEM-07", "NET-02", "C-06")
	_, err := d.claim(first, "MEM-07", 1)
	refused(t, err, "写明要占用的资源")
	taken, err := d.claim(first, "MEM-07", 1, "server/src/mob.rs")
	ok(t, err)
	again, err := d.claim(first, "MEM-07", 1, "server/src/mob.rs")
	ok(t, err)
	same(t, "重复提交的领取编号", again.ClaimID, taken.ClaimID)
	same(t, "重复提交标记", again.Replayed, true)
	_, err = d.claim(second, "NET-02", 1, "server/src/mob.rs")
	refused(t, err, "资源已被占用")
	_, err = d.claim(second, "C-06", 1, "!server")
	refused(t, err, "资源已被占用")
	refused(t, d.finish(second, "MEM-07", 2), "领取编号已作废")
	_, err = d.svc.HandoffTask(first, d.Project, d.note("MEM-07", 2))
	ok(t, err)
	_, err = d.claim(third, "MEM-07", 3, "server/src/mob.rs")
	ok(t, err)
	ok(t, d.finish(third, "MEM-07", 4))
	refused(t, d.accept(third, "MEM-07", 5), "不能验收自己的交付")
	ok(t, d.accept(second, "MEM-07", 5))
	same(t, "状态", d.get("MEM-07").Status, "done")
	_, err = d.claim(first, "MEM-07", 6, "x/y")
	refused(t, err, "不可领取")
}

// 旧 test_tasks.test_directed_inbox、test_serial
func TestOfferAndInbox(t *testing.T) {
	d := newDesk(t)
	first, _ := d.Agent("first")
	second, _ := d.Agent("second")
	third, thirdRef := d.Agent("third")
	d.add("NET-02", "MEM-07")
	offer := task.OfferInput{Target: at("NET-02", 1), To: thirdRef, Resources: []string{"!server"}}
	first1, err := d.svc.OfferTask(first, d.Project, offer)
	ok(t, err)
	repeat, err := d.svc.OfferTask(first, d.Project, offer)
	ok(t, err)
	same(t, "重复分配的批次", repeat.Batch, first1.Batch)
	same(t, "分配人看不到领取编号", first1.ClaimID, "")
	inbox, err := d.svc.ListInbox(third, d.Project)
	ok(t, err)
	same(t, "收件", len(inbox), 1)
	others, _ := d.svc.ListInbox(second, d.Project)
	same(t, "别人的收件", len(others), 0)
	_, err = d.svc.AckInbox(second, d.Project, inbox[0].Seq, false)
	refused(t, err, "没有这条通知")
	_, err = d.claim(second, "MEM-07", 1, "server/src/mob.rs")
	refused(t, err, "资源已被占用")
	_, err = d.svc.CancelOffer(second, d.Project, task.CancelOfferInput{Target: at("NET-02", 2)})
	refused(t, err, "只有分配人")
	_, err = d.claim(second, "NET-02", 2)
	refused(t, err, "已分配给别人")
	_, err = d.claim(third, "NET-02", 2, "other/a")
	refused(t, err, "不要再填")
	_, err = d.claim(third, "NET-02", 2)
	ok(t, err)
	inbox, _ = d.svc.ListInbox(third, d.Project)
	same(t, "领取后收件清空", len(inbox), 0)
	back, _ := d.svc.ListInbox(first, d.Project)
	same(t, "分配人收到通知", len(back), 1)
	for range 2 {
		_, err = d.svc.AckInbox(first, d.Project, back[0].Seq, false)
		ok(t, err)
	}
	_, err = d.svc.BlockTask(third, d.Project, d.note("NET-02", 3))
	ok(t, err)
	stale := d.note("NET-02", 5)
	_, err = d.claim(second, "NET-02", 4, "!server")
	ok(t, err)
	_, err = d.svc.CheckpointTask(third, d.Project, stale)
	refused(t, err, "领取编号已作废")
}

func TestCancelOffer(t *testing.T) {
	d := newDesk(t)
	first, _ := d.Agent("first")
	second, ref := d.Agent("second")
	d.add("A-1")
	_, err := d.svc.OfferTask(first, d.Project, task.OfferInput{Target: at("A-1", 1), To: ref, Resources: []string{"a/b"}})
	ok(t, err)
	_, err = d.svc.CancelOffer(first, d.Project, task.CancelOfferInput{Target: at("A-1", 2)})
	ok(t, err)
	_, err = d.claim(second, "A-1", 3)
	refused(t, err, "写明要占用的资源")
	_, err = d.claim(second, "A-1", 3, "a/b")
	ok(t, err)
	_, readRef := d.Agent("reader", access.ScopeRead)
	d.add("A-2")
	_, err = d.svc.OfferTask(first, d.Project, task.OfferInput{Target: at("A-2", 1), To: readRef, Resources: []string{"c/d"}})
	refused(t, err, "不是本 project 里可以接任务的成员")
}

// 旧 test_tasks.test_scope_and_receipt、test_transfer
func TestStaleRevisionAndTransfer(t *testing.T) {
	d := newDesk(t)
	first, _ := d.Agent("first")
	second, _ := d.Agent("second")
	d.add("C-06")
	_, err := d.claim(first, "C-06", 1, "!plugins")
	ok(t, err)
	_, err = d.svc.CheckpointTask(first, d.Project, d.note("C-06", 2))
	ok(t, err)
	refused(t, d.finish(first, "C-06", 2), "最新修订是 3")
	empty := d.note("C-06", 3)
	empty.Evidence = nil
	_, err = d.svc.FinishTask(first, d.Project, empty)
	refused(t, err, "至少一条证据")
	old := d.note("C-06", 5)
	_, err = d.svc.HandoffTask(first, d.Project, d.note("C-06", 3))
	ok(t, err)
	refused(t, d.accept(second, "C-06", 4), "没有待验收")
	_, err = d.claim(second, "C-06", 4, "!plugins")
	ok(t, err)
	// 旧持有者拿着旧编号，即使知道最新修订也写不进来。
	_, err = d.svc.FinishTask(first, d.Project, old)
	refused(t, err, "领取编号已作废")
	same(t, "修订", d.get("C-06").Revision, 5)
	same(t, "交接内容", d.get("C-06").Notes[0].Next, "复核")
}

// 同一个 AI 重新领取后，上一批的编号也不能再用。
func TestOldClaimOfSameHolderIsVoid(t *testing.T) {
	d := newDesk(t)
	first, _ := d.Agent("first")
	d.add("A-1")
	_, err := d.claim(first, "A-1", 1, "a/b")
	ok(t, err)
	old := d.note("A-1", 4)
	_, err = d.svc.HandoffTask(first, d.Project, d.note("A-1", 2))
	ok(t, err)
	_, err = d.claim(first, "A-1", 3, "a/b")
	ok(t, err)
	_, err = d.svc.CheckpointTask(first, d.Project, old)
	refused(t, err, "领取编号已作废")
}

// 旧 test_tasks.test_fill_missing_criteria
func TestAcceptanceCriteria(t *testing.T) {
	d := newDesk(t)
	agent, _ := d.Agent("agent")
	other, _ := d.Agent("other")
	_, err := d.svc.CreateTask(d.Owner, d.Project, task.CreateTaskInput{NewTask: task.NewTask{Key: "A-3", Title: "无条件"}})
	ok(t, err)
	set := func(who any, revision int, values ...string) (*task.Result, error) {
		ctx := agent
		if who == "owner" {
			ctx = d.Owner
		}
		return d.svc.EditTask(ctx, d.Project, task.EditTaskInput{Target: at("A-3", revision), Acceptance: &values})
	}
	for _, value := range []string{" ", ""} {
		_, err = set("agent", 1, value)
		refused(t, err, "不能为空")
	}
	one, err := set("agent", 1, "条件")
	ok(t, err)
	two, err := set("agent", 1, "条件")
	ok(t, err)
	same(t, "重复提交", two.Revision, one.Revision)
	_, err = set("agent", 2, "覆盖")
	refused(t, err, "AI 不能改写")
	_, err = set("owner", 2, "真人改写")
	ok(t, err)
	_, err = d.claim(other, "A-3", 3, "a/b")
	ok(t, err)
	_, err = set("owner", 4, "派发中")
	refused(t, err, "不能改")
	same(t, "条件", d.get("A-3").Acceptance[0], "真人改写")
}

// 旧 test_tasks.test_create、test_store 中的依赖与就绪通知
func TestPrerequisites(t *testing.T) {
	d := newDesk(t)
	first, _ := d.Agent("first")
	second, _ := d.Agent("second")
	d.add("NET-02")
	_, err := d.svc.CreateTask(first, d.Project, task.CreateTaskInput{NewTask: task.NewTask{Key: "C-NEW", Title: "新项", Requires: []string{"NET-02"}}})
	ok(t, err)
	_, err = d.svc.CreateTask(first, d.Project, task.CreateTaskInput{NewTask: task.NewTask{Key: "c-new", Title: "重号"}})
	refused(t, err, "已存在")
	_, err = d.claim(second, "C-NEW", 1, "plugins/a")
	refused(t, err, "前置任务未完成：NET-02")
	refused(t, d.require(first, "NET-02", 1, "C-NEW"), "循环前置")
	list, err := d.svc.ListTasks(first, d.Project, task.ListInput{Lane: "ready"})
	ok(t, err)
	same(t, "可领", keysOf(list.Items), "NET-02")
	_, err = d.claim(first, "NET-02", 1, "server/a")
	ok(t, err)
	ok(t, d.finish(first, "NET-02", 2))
	_, err = d.claim(second, "C-NEW", 1, "plugins/a")
	refused(t, err, "前置任务未完成")
	ok(t, d.accept(second, "NET-02", 3))
	_, err = d.claim(second, "C-NEW", 1, "plugins/a")
	ok(t, err)
}

// 旧 test_task_store.test_cycle 中的就绪通知：前置完成时，之前做过下游的人会收到提醒。
func TestPrerequisiteNotice(t *testing.T) {
	d := newDesk(t)
	first, _ := d.Agent("first")
	second, _ := d.Agent("second")
	d.add("NET-02", "UI-1")
	_, err := d.claim(second, "UI-1", 1, "ui/a")
	ok(t, err)
	_, err = d.svc.HandoffTask(second, d.Project, d.note("UI-1", 2))
	ok(t, err)
	ok(t, d.require(first, "UI-1", 3, "NET-02"))
	_, err = d.claim(first, "NET-02", 1, "server/a")
	ok(t, err)
	ok(t, d.finish(first, "NET-02", 2))
	ok(t, d.accept(second, "NET-02", 3))
	inbox, err := d.svc.ListInbox(second, d.Project)
	ok(t, err)
	for _, item := range inbox {
		if strings.Contains(item.Message, "前置任务已完成：NET-02") {
			t.Fatal("自己验收的不用再通知自己")
		}
	}
	_, err = d.svc.ReopenTask(d.Owner, d.Project, task.ReviewInput{Target: task.Target{Key: "NET-02", Revision: 4}, Reason: "漏了一处"})
	ok(t, err)
	_, err = d.claim(first, "NET-02", 5, "server/a")
	ok(t, err)
	ok(t, d.finish(first, "NET-02", 6))
	third, _ := d.Agent("third")
	ok(t, d.accept(third, "NET-02", 7))
	inbox, err = d.svc.ListInbox(second, d.Project)
	ok(t, err)
	same(t, "最新通知", inbox[len(inbox)-1].Message, "前置任务已完成：NET-02")
}

func TestReturnAndReopen(t *testing.T) {
	d := newDesk(t)
	first, _ := d.Agent("first")
	second, _ := d.Agent("second")
	d.add("A-1")
	_, err := d.claim(first, "A-1", 1, "a/b")
	ok(t, err)
	ok(t, d.finish(first, "A-1", 2))
	review := func(revision int) task.ReviewInput {
		return task.ReviewInput{Target: at("A-1", revision), Reason: "缺测试"}
	}
	_, err = d.svc.ReturnTask(first, d.Project, review(3))
	refused(t, err, "不能验收自己的交付")
	_, err = d.svc.AcceptTask(second, d.Project, task.ReviewInput{Target: at("A-1", 3), Reason: " "})
	refused(t, err, "请填写验收依据")
	_, err = d.svc.ReturnTask(second, d.Project, review(3))
	ok(t, err)
	inbox, _ := d.svc.ListInbox(first, d.Project)
	same(t, "执行者收到退回", inbox[len(inbox)-1].Detail, "缺测试")
	_, err = d.claim(first, "A-1", 4, "a/b")
	ok(t, err)
	ok(t, d.finish(first, "A-1", 5))
	ok(t, d.accept(second, "A-1", 6))
	_, err = d.svc.ReopenTask(second, d.Project, review(7))
	refused(t, err, "没有权限")
	_, err = d.svc.ReopenTask(d.Owner, d.Project, review(7))
	ok(t, err)
	same(t, "阶段", d.get("A-1").Stage, "stopped")
}

func TestIdempotencyKey(t *testing.T) {
	d := newDesk(t)
	in := task.CreateTaskInput{NewTask: task.NewTask{Title: "一次"}, RequestID: "req-1"}
	one, err := d.svc.CreateTask(d.Owner, d.Project, in)
	ok(t, err)
	two, err := d.svc.CreateTask(d.Owner, d.Project, in)
	ok(t, err)
	same(t, "重试没有重复创建", two.Key, one.Key)
	in.Title = "另一件"
	_, err = d.svc.CreateTask(d.Owner, d.Project, in)
	refused(t, err, "已用于另一个请求")
	other, _ := d.Agent("other")
	three, err := d.svc.CreateTask(other, d.Project, in)
	ok(t, err)
	if three.Key == one.Key {
		t.Fatal("不同操作者的幂等键不应互相影响")
	}
}
