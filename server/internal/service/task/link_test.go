package task_test

import (
	"slices"
	"strings"
	"testing"

	"gandi.icu/agent-desk/internal/service/task"
)

func linked(d *desk, key, kind, other string) bool {
	return slices.ContainsFunc(d.get(key).Links, func(l task.LinkView) bool { return l.Kind == kind && l.Key == other && !l.Inward })
}

// 旧 test_links.test_merge_restore
func TestMergeAndUndo(t *testing.T) {
	d := newDesk(t)
	d.add("A", "B", "C", "D")
	first, _ := d.Agent("first")
	stranger, _ := d.Agent("stranger")
	ok(t, d.require(first, "C", 1, "B"))
	ok(t, d.require(first, "B", 1, "D"))
	in := task.MergeInput{Target: at("A", 1), Sources: map[string]int{"B": 2}, Downstream: map[string]int{"C": 2}, Reason: "duplicate"}
	out, err := d.svc.MergeTasks(first, d.Project, in)
	ok(t, err)
	again, err := d.svc.MergeTasks(first, d.Project, in)
	ok(t, err)
	same(t, "重复提交", again.Seq, out.Seq)
	if !slices.Contains(d.get("A").Acceptance, "[B] verify B") {
		t.Fatal("验收条件没有并入")
	}
	same(t, "继承前置", linked(d, "A", "requires", "D"), true)
	same(t, "下游改指主任务", linked(d, "C", "requires", "A"), true)
	same(t, "来源", d.get("B").Stage, "merged")
	list, _ := d.svc.ListTasks(first, d.Project, task.ListInput{})
	if strings.Contains(keysOf(list.Items), "B") {
		t.Fatal("已合并的任务仍在列表")
	}
	_, err = d.claim(first, "B", 3, "x/y")
	refused(t, err, "已合并或废止")
	undo := task.UndoInput{Target: at("A", 2), Seq: out.Seq, Reason: "undo"}
	_, err = d.svc.UndoLink(stranger, d.Project, undo)
	refused(t, err, "只有原操作者")
	_, err = d.svc.UndoLink(first, d.Project, undo)
	ok(t, err)
	same(t, "下游恢复", linked(d, "C", "requires", "B"), true)
	same(t, "验收条件恢复", strings.Join(d.get("A").Acceptance, "|"), "verify A")
	same(t, "来源恢复", d.get("B").Stage, "idle")
}

// 旧 test_links.test_cycle_stale_and_active
func TestMergeRefusals(t *testing.T) {
	d := newDesk(t)
	d.add("A", "B", "C")
	first, _ := d.Agent("first")
	second, _ := d.Agent("second")
	ok(t, d.require(first, "C", 1, "B"))
	ok(t, d.require(first, "A", 1, "C"))
	merge := func(downstream int) error {
		_, err := d.svc.MergeTasks(first, d.Project, task.MergeInput{
			Target: at("A", 2), Sources: map[string]int{"B": 1}, Downstream: map[string]int{"C": downstream}, Reason: "why"})
		return err
	}
	refused(t, merge(1), "最新修订是 2")
	refused(t, merge(2), "循环前置")
	retire := func(revision int) error {
		_, err := d.svc.RetireTask(first, d.Project, task.ReviewInput{Target: at("B", revision), Reason: "why"})
		return err
	}
	refused(t, retire(1), "以 B 为前置")
	same(t, "失败后不变", linked(d, "C", "requires", "B"), true)
	_, err := d.claim(second, "B", 1, "x/y")
	ok(t, err)
	refused(t, retire(2), "现在不能调整")
}

// 旧 test_links.test_retire
func TestRetireAndUndo(t *testing.T) {
	d := newDesk(t)
	d.add("A")
	out, err := d.svc.RetireTask(d.Owner, d.Project, task.ReviewInput{Target: at("A", 1), Reason: "obsolete"})
	ok(t, err)
	same(t, "阶段", d.get("A").Stage, "retired")
	_, err = d.svc.UndoLink(d.Owner, d.Project, task.UndoInput{Target: at("A", 2), Seq: out.Seq, Reason: "oops"})
	ok(t, err)
	same(t, "阶段", d.get("A").Stage, "idle")
}

// 旧 test_links.test_group_and_cover
func TestClaimGroupAndCover(t *testing.T) {
	d := newDesk(t)
	d.add("A", "B", "C", "D")
	first, _ := d.Agent("first")
	second, _ := d.Agent("second")
	third, _ := d.Agent("third")
	_, err := d.claim(second, "D", 1, "!x")
	ok(t, err)
	group := task.ClaimGroupInput{Target: at("A", 1), Resources: []string{"!y"}, Reason: "shared",
		Others: map[string]task.GroupMember{"B": {Revision: 1, Resources: []string{"x/file"}}}}
	_, err = d.svc.ClaimGroup(first, d.Project, group)
	refused(t, err, "资源已被占用")
	same(t, "整组不动", d.get("A").Stage, "idle")
	group.Others["B"] = task.GroupMember{Revision: 1, Resources: []string{"y/file", "!y"}}
	out, err := d.svc.ClaimGroup(first, d.Project, group)
	ok(t, err)
	d.claims["A"], d.claims["B"] = out.ClaimID, out.Group[0].ClaimID
	_, err = d.claim(third, "C", 1, "y/file")
	refused(t, err, "资源已被占用")
	_, err = d.svc.CoverTask(first, d.Project, task.CoverInput{Target: at("A", 2), ClaimID: d.claims["A"], Other: at("B", 2),
		Done: "reuse", Next: "check", Evidence: task.Evidence{Ref: "AGENTS.md"}})
	ok(t, err)
	same(t, "剩余工作", d.get("B").NextStep, "check")
	ok(t, d.finish(first, "A", 3))
	same(t, "B 仍在手", d.get("B").Stage, "running")
	_, err = d.claim(third, "C", 1, "y/file")
	refused(t, err, "资源已被占用")
	ok(t, d.finish(first, "B", 3))
	_, err = d.claim(third, "C", 1, "y/file")
	ok(t, err)
}

// 旧 test_links.test_group_hard_gate
func TestGroupRespectsPrerequisites(t *testing.T) {
	d := newDesk(t)
	d.add("A", "B", "C")
	first, _ := d.Agent("first")
	ok(t, d.require(first, "B", 1, "C"))
	_, err := d.svc.ClaimGroup(first, d.Project, task.ClaimGroupInput{Target: at("A", 1), Resources: []string{"y/a"}, Reason: "shared",
		Others: map[string]task.GroupMember{"B": {Revision: 2, Resources: []string{"y/a"}}}})
	refused(t, err, "前置任务未完成")
	same(t, "整组不动", d.get("A").Stage, "idle")
}

// 旧 test_links.test_split_related
func TestSplitAndRelated(t *testing.T) {
	d := newDesk(t)
	d.add("A")
	first, _ := d.Agent("first")
	_, err := d.svc.SplitTask(first, d.Project, task.SplitInput{Target: at("A", 1), Reason: "new",
		Children: []task.NewTask{{Key: "B", Title: "共同背包刷新 B"}}})
	ok(t, err)
	related, err := d.svc.FindRelated(first, d.Project, "B")
	ok(t, err)
	same(t, "相关任务", related[0].Key, "A")
	_, err = d.claim(first, "A", 2, "x/y")
	refused(t, err, "前置任务未完成：B")
}

// 旧 test_links.test_stale_undo_and_split_rollback
func TestStaleUndoAndSplitRollback(t *testing.T) {
	d := newDesk(t)
	d.add("A", "B")
	first, _ := d.Agent("first")
	_, err := d.svc.SplitTask(first, d.Project, task.SplitInput{Target: at("A", 1), Reason: "split",
		Children: []task.NewTask{{Key: "C", Title: "C"}, {Key: "B", Title: "B"}}})
	refused(t, err, "编号 B 已存在")
	_, err = d.svc.GetTask(first, d.Project, "C")
	refused(t, err, "没有任务")
	out, err := d.svc.MergeTasks(first, d.Project, task.MergeInput{Target: at("A", 1), Sources: map[string]int{"B": 1}, Reason: "duplicate"})
	ok(t, err)
	_, err = d.claim(first, "A", 2, "x/y")
	ok(t, err)
	_, err = d.svc.UndoLink(first, d.Project, task.UndoInput{Target: at("A", 3), Seq: out.Seq, Reason: "unsafe"})
	refused(t, err, "之后又有变化")
	same(t, "来源", d.get("B").Stage, "merged")
}
