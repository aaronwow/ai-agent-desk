package task_test

import (
	"context"
	"testing"

	"gandi.icu/agent-desk/internal/service/access"
	"gandi.icu/agent-desk/internal/service/task"
)

func planDesk(t *testing.T) (*desk, context.Context) {
	d := newDesk(t)
	d.add("C-1", "C-2", "S-1", "S-2", "S-3")
	lead, _ := d.Agent("lead", access.ScopeWork, access.ScopeReview, access.ScopeManage)
	return d, lead
}

func item(key, tier, group, reason string, position int) task.PlanItem {
	return task.PlanItem{Key: key, Tier: tier, Group: group, Reason: reason, Position: &position}
}

func fullPlan() task.PlanInput {
	return task.PlanInput{
		Groups: []task.PlanGroup{{Key: "battle", Title: "战斗", Rank: 20, Goal: "两端一致"}, {Key: "session", Title: "入场", Rank: 10, Goal: "可重连"}},
		Tasks: []task.PlanItem{item("C-1", "P0", "battle", "有偏差", 5), item("S-1", "P0", "battle", "同链", 0),
			item("S-2", "P0", "session", "前提", 0), item("C-2", "P1", "session", "其次", 0)},
	}
}

func (d *desk) order(in task.ListInput) string {
	d.t.Helper()
	if in.Lane == "" {
		in.Lane = "ready"
	}
	out, err := d.svc.ListTasks(d.Owner, d.Project, in)
	ok(d.t, err)
	return keysOf(out.Items)
}

// 旧 test_priority.test_missing_table_degrades、test_order_and_revision
func TestPlanOrder(t *testing.T) {
	d, lead := planDesk(t)
	same(t, "未排序时", d.order(task.ListInput{}), "C-1 C-2 S-1 S-2 S-3")
	out, err := d.svc.PlanTasks(lead, d.Project, fullPlan())
	ok(t, err)
	same(t, "改动数", out.Changed, 4)
	same(t, "次序", d.order(task.ListInput{}), "S-2 S-1 C-1 C-2 S-3")
	same(t, "按组", d.order(task.ListInput{Group: "session"}), "S-2 C-2")
	same(t, "限量", d.order(task.ListInput{PageSize: 1}), "S-2")
	same(t, "修订不变", d.get("C-1").Revision, 1)
	out, err = d.svc.PlanTasks(lead, d.Project, fullPlan())
	ok(t, err)
	same(t, "重复提交", out.Changed, 0)
	worker, _ := d.Agent("worker")
	_, err = d.svc.PlanTasks(worker, d.Project, fullPlan())
	refused(t, err, "没有权限")
	groups, err := d.svc.ListGroups(d.Owner, d.Project)
	ok(t, err)
	same(t, "分组次序", groups[0].Key+" "+groups[1].Key, "session battle")
}

// 旧 test_priority.test_plan_is_atomic
func TestPlanIsAtomic(t *testing.T) {
	d, lead := planDesk(t)
	for reason, tasks := range map[string][]task.PlanItem{
		"没有分组":  {item("C-1", "P0", "battle", "可行", 0), item("C-2", "P0", "nowhere", "无此组", 0)},
		"优先级须为": {item("C-1", "P7", "battle", "x", 0)},
		"请填写排序": {item("C-1", "P0", "battle", " ", 0)},
		"重复":    {item("C-1", "P0", "battle", "x", 0), item("c-1", "P0", "battle", "x", 0)},
		"没有任务":  {item("C-1", "P0", "battle", "x", 0), item("NOPE", "P0", "battle", "x", 0)},
	} {
		in := fullPlan()
		in.Tasks = tasks
		_, err := d.svc.PlanTasks(lead, d.Project, in)
		refused(t, err, reason)
	}
	same(t, "没有留下任何排序", d.get("C-1").Tier, "")
	groups, _ := d.svc.ListGroups(d.Owner, d.Project)
	same(t, "也没有留下分组", len(groups), 0)
}

// 旧 test_priority.test_change_keeps_history_and_clear
func TestPlanHistoryAndClear(t *testing.T) {
	d, lead := planDesk(t)
	_, err := d.svc.PlanTasks(lead, d.Project, fullPlan())
	ok(t, err)
	_, err = d.svc.PlanTasks(lead, d.Project, task.PlanInput{Tasks: []task.PlanItem{
		item("C-2", "P0", "battle", "提级", 50), item("C-1", "none", "", "撤下", 50)}})
	ok(t, err)
	same(t, "提级", d.get("C-2").Tier, "P0")
	same(t, "撤下", d.get("C-1").Tier+d.get("C-1").GroupKey, "")
	plans := 0
	for _, event := range d.get("C-2").Events {
		if event.Action == "plan" {
			plans++
		}
	}
	same(t, "排序记录", plans, 2)
}

// 旧 test_priority.test_lanes
func TestLanes(t *testing.T) {
	d, lead := planDesk(t)
	worker, _ := d.Agent("worker")
	_, err := d.svc.PlanTasks(lead, d.Project, fullPlan())
	ok(t, err)
	ok(t, d.require(lead, "C-1", 1, "S-1"))
	_, err = d.svc.ShiftTasks(lead, d.Project, task.ShiftInput{Paused: true, Tasks: []task.ShiftItem{{Key: "S-2", Reason: "等素材"}}})
	ok(t, err)
	_, err = d.claim(worker, "S-1", 1, "a/b")
	ok(t, err)
	ok(t, d.finish(worker, "S-1", 2))
	_, err = d.claim(worker, "C-2", 1, "a/b")
	ok(t, err)
	for lane, want := range map[string]string{"ready": "S-3", "paused": "S-2", "review": "S-1", "active": "C-2", "blocked": "C-1"} {
		same(t, lane, d.order(task.ListInput{Lane: lane}), want)
	}
	_, err = d.claim(worker, "S-2", 2, "c/d")
	refused(t, err, "已暂停")
}

// 旧 test_priority.test_resume_and_pause
func TestPauseAndResume(t *testing.T) {
	d, lead := planDesk(t)
	worker, _ := d.Agent("worker")
	_, err := d.svc.PlanTasks(lead, d.Project, fullPlan())
	ok(t, err)
	_, err = d.claim(worker, "S-2", 1, "a/b")
	ok(t, err)
	_, err = d.svc.HandoffTask(worker, d.Project, d.note("S-2", 2))
	ok(t, err)
	_, err = d.claim(worker, "C-2", 1, "a/b")
	ok(t, err)
	shift := func(paused bool, items ...string) error {
		in := task.ShiftInput{Paused: paused}
		for i := 0; i < len(items); i += 2 {
			in.Tasks = append(in.Tasks, task.ShiftItem{Key: items[i], Reason: items[i+1]})
		}
		_, err := d.svc.ShiftTasks(lead, d.Project, in)
		return err
	}
	ok(t, shift(true, "S-1", "等", "S-2", "等"))
	refused(t, shift(false, "S-1", " "), "请填写理由")
	refused(t, shift(false, "S-1", "a", "S-1", "b"), "重复")
	refused(t, shift(false, "S-3", "not paused"), "没有变化")
	refused(t, shift(false, "S-1", "ok", "C-2", "held"), "不能暂停或恢复")
	same(t, "失败不留痕", d.get("S-1").Status, "paused")
	ok(t, shift(false, "S-1", "free", "S-2", "free"))
	same(t, "没做过的回到待办", d.get("S-1").Status, "todo")
	same(t, "做过的回到进行中", d.get("S-2").Status, "doing")
	same(t, "修订加一", d.get("S-1").Revision, 3)
	same(t, "次序", d.order(task.ListInput{}), "S-2 S-1 C-1 S-3")
	refused(t, shift(true, "C-2", "held"), "不能暂停或恢复")
}

// 旧 test_priority.test_grade
func TestLevels(t *testing.T) {
	d, lead := planDesk(t)
	_, err := d.svc.PlanTasks(lead, d.Project, task.PlanInput{Tasks: []task.PlanItem{
		{Key: "C-1", Level: "easy"}, {Key: "C-2", Level: "hard", LevelNote: "取证外派"}}})
	ok(t, err)
	_, err = d.svc.PlanTasks(lead, d.Project, task.PlanInput{Tasks: []task.PlanItem{{Key: "C-1", Level: "trivial"}}})
	refused(t, err, "难度须为")
	same(t, "按难度", d.order(task.ListInput{Level: "easy"}), "C-1")
	same(t, "分工", d.get("C-2").LevelNote, "取证外派")
	same(t, "只改难度不动优先级", d.get("C-1").Tier, "")
}
