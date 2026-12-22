package task

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/gogf/gf/v2/errors/gerror"

	"gandi.icu/agent-desk/internal/dao"
	"gandi.icu/agent-desk/internal/model/do"
	"gandi.icu/agent-desk/internal/model/entity"
	"gandi.icu/agent-desk/internal/service/access"
	"gandi.icu/agent-desk/utility/apperror"
)

type LinkInput struct {
	Target
	Other  string `json:"other"`
	Kind   string `json:"kind"` // requires 或 related
	Remove bool   `json:"remove"`
	Reason string `json:"reason"`
}

// LinkTasks 增加或去掉前置、关联。去掉前置等于放行，只有真人或管理者可以。
func (s *Service) LinkTasks(ctx context.Context, projectID int64, in LinkInput) (*Result, error) {
	c := call{action: "link", requestID: in.RequestID, args: in, implicit: true}
	return s.write(ctx, projectID, access.ScopeWork, c, func(ctx context.Context, u *unit) (*Result, error) {
		if in.Kind != linkRequires && in.Kind != linkRelated {
			return nil, apperror.InvalidInput("关联类型须为 requires 或 related")
		}
		task, err := u.load(ctx, in.Target)
		if err != nil {
			return nil, err
		}
		if in.Kind == linkRequires && slices.Contains([]string{stageRunning, stageOffered, stageReview}, task.Stage) {
			return nil, apperror.RuleViolation("%s %s，请先交接再改前置", task.Key, stageLabel(task.Stage))
		}
		action, label := "link", map[string]string{linkRequires: "前置", linkRelated: "关联"}[in.Kind]
		if in.Remove {
			if in.Kind == linkRequires && u.actor.IsAgent() && !u.actor.Can(access.ScopeManage) {
				return nil, apperror.Forbidden("AI 去掉前置需要管理权限")
			}
			other, err := u.find(ctx, in.Other)
			if err != nil {
				return nil, err
			}
			removed, err := u.deleteEdge(ctx, edge{in.Kind, task.Id, other.Id})
			if err != nil {
				return nil, err
			}
			if removed == 0 {
				return nil, apperror.NotFound("%s 和 %s 没有这个关联", task.Key, other.Key)
			}
			action, label = "unlink", "去掉"+label
		} else if err = u.link(ctx, task, in.Other, in.Kind); err != nil {
			return nil, err
		}
		detail := strings.TrimSpace(label + " " + strings.ToUpper(in.Other) + " " + in.Reason)
		if _, err = u.save(ctx, task, do.Task{}, action, detail, nil); err != nil {
			return nil, err
		}
		return u.result(ctx, task)
	})
}

type SplitInput struct {
	Target
	Children []NewTask `json:"children"`
	Reason   string    `json:"reason"`
}

// adjustable 判断任务可以被重组：没人在做、没完成，或本人正在做。
func (u *unit) adjustable(task *entity.Task, own bool) error {
	idle := slices.Contains([]string{stageIdle, stageBlocked, stageStopped}, task.Stage) && task.Status != statusDone
	if idle || (own && task.Stage == stageRunning && task.Holder == u.actor.Ref) {
		return nil
	}
	return apperror.Conflict("%s %s，现在不能调整", task.Key, stageLabel(task.Stage))
}

// SplitTask 拆出子任务。原任务保留总验收，要等子任务全部完成才能领取。
func (s *Service) SplitTask(ctx context.Context, projectID int64, in SplitInput) (*Result, error) {
	c := call{action: "split", requestID: in.RequestID, args: in, implicit: true}
	return s.write(ctx, projectID, access.ScopeWork, c, func(ctx context.Context, u *unit) (*Result, error) {
		reason, err := requiredText("拆分理由", in.Reason, 500)
		if err != nil {
			return nil, err
		}
		if len(in.Children) == 0 || len(in.Children) > 30 {
			return nil, apperror.InvalidInput("请填写 1 至 30 个子任务")
		}
		task, err := u.load(ctx, in.Target)
		if err != nil {
			return nil, err
		}
		if err = u.adjustable(task, false); err != nil {
			return nil, err
		}
		var keys []string
		for _, body := range in.Children {
			child, err := u.create(ctx, body)
			if err != nil {
				return nil, err
			}
			keys = append(keys, child.Key)
			if err = u.insertEdge(ctx, edge{linkRequires, task.Id, child.Id}); err != nil {
				return nil, err
			}
			if err = u.insertEdge(ctx, edge{linkParent, child.Id, task.Id}); err != nil {
				return nil, err
			}
		}
		if err = u.ensureAcyclic(ctx); err != nil {
			return nil, err
		}
		if _, err = u.save(ctx, task, do.Task{}, "split", "拆分为 "+strings.Join(keys, "、")+"："+reason, nil); err != nil {
			return nil, err
		}
		result, err := u.result(ctx, task)
		if err == nil {
			result.Created = keys
		}
		return result, err
	})
}

// linkSnapshot 是合并或废止前的样子，用于撤销。
type linkSnapshot struct {
	IDs    []int64               `json:"ids"`
	Before []edge                `json:"before"`
	After  []edge                `json:"after"`
	Tasks  map[int64]taskRestore `json:"tasks"`
}

type taskRestore struct {
	Revision   int    `json:"revision"`
	Stage      string `json:"stage"`
	Next       string `json:"next"`
	Acceptance string `json:"acceptance"`
}

type MergeInput struct {
	Target
	// Sources 是被合并的任务及其修订号，Downstream 是以它们为前置的其他任务及修订号。
	Sources    map[string]int `json:"sources"`
	Downstream map[string]int `json:"downstream"`
	Reason     string         `json:"reason"`
}

// MergeTasks 把重复任务并入主任务，验收条件一并带上，下游前置改指主任务。
func (s *Service) MergeTasks(ctx context.Context, projectID int64, in MergeInput) (*Result, error) {
	c := call{action: "merge", requestID: in.RequestID, args: in, implicit: true}
	return s.write(ctx, projectID, access.ScopeWork, c, func(ctx context.Context, u *unit) (*Result, error) {
		reason, err := requiredText("合并理由", in.Reason, 500)
		if err != nil {
			return nil, err
		}
		if len(in.Sources) == 0 || len(in.Sources) > 20 {
			return nil, apperror.InvalidInput("请填写 1 至 20 个被合并的任务")
		}
		main, err := u.load(ctx, in.Target)
		if err != nil {
			return nil, err
		}
		if err = u.adjustable(main, true); err != nil {
			return nil, err
		}
		var (
			members  = []*entity.Task{main}
			ids      = []int64{main.Id}
			keys     []string
			criteria []string
			touched  = map[int64]*entity.Task{main.Id: main}
		)
		for _, key := range sortedKeys(in.Sources) {
			source, err := u.load(ctx, Target{Key: key, Revision: in.Sources[key]})
			if err != nil {
				return nil, err
			}
			if touched[source.Id] != nil {
				return nil, apperror.InvalidInput("任务重复 %s", source.Key)
			}
			if err = u.adjustable(source, false); err != nil {
				return nil, err
			}
			if source.Type != main.Type {
				return nil, apperror.RuleViolation("%s 与 %s 类型不同，不能合并", source.Key, main.Key)
			}
			touched[source.Id] = source
			members, ids, keys = append(members, source), append(ids, source.Id), append(keys, source.Key)
		}
		for _, member := range members {
			var values []string
			if err = json.Unmarshal([]byte(member.Acceptance), &values); err != nil {
				return nil, gerror.Wrap(err, "decode acceptance")
			}
			if len(values) == 0 {
				return nil, apperror.RuleViolation("合并前请补上 %s 的验收条件", member.Key)
			}
			for _, value := range values {
				if member != main {
					value = "[" + member.Key + "] " + value
				}
				criteria = append(criteria, value)
			}
		}
		before, err := u.edges(ctx, ids)
		if err != nil {
			return nil, err
		}
		after, downstream, err := mergeEdges(before, ids)
		if err != nil {
			return nil, err
		}
		for _, id := range downstream {
			task := &entity.Task{}
			if err = dao.Task.Ctx(ctx).Where(dao.Task.Columns().Id, id).Scan(task); err != nil {
				return nil, gerror.Wrap(err, "load downstream task")
			}
			revision := 0
			for key, value := range in.Downstream {
				if strings.EqualFold(key, task.Key) {
					revision = value
				}
			}
			if revision == 0 {
				return nil, apperror.RuleViolation("%s 以被合并的任务为前置，请在 downstream 里填写它的修订号 %d", task.Key, task.Revision)
			}
			if task, err = u.load(ctx, Target{Key: task.Key, Revision: revision}); err != nil {
				return nil, err
			}
			if err = u.adjustable(task, false); err != nil {
				return nil, err
			}
			touched[id] = task
		}
		snapshot := linkSnapshot{IDs: ids, Before: before, After: after, Tasks: restorePoints(touched)}
		if err = u.replaceEdges(ctx, before, after); err != nil {
			return nil, err
		}
		if main.Stage == stageRunning {
			if err = u.prerequisitesDone(ctx, main); err != nil {
				return nil, err
			}
		}
		raw, err := json.Marshal(criteria)
		if err != nil {
			return nil, gerror.Wrap(err, "encode acceptance")
		}
		for _, id := range sortedIDs(touched) {
			task := touched[id]
			if task == main {
				continue
			}
			change, detail := do.Task{}, "前置改为 "+main.Key
			if slices.Contains(ids, id) {
				detail = "合并至 " + main.Key + "：" + reason
				change = do.Task{Stage: stageMerged, NextStep: detail}
			}
			seq, err := u.save(ctx, task, change, "merge_member", detail, nil)
			if err != nil {
				return nil, err
			}
			if err = u.notify(ctx, seq, task.Key+" "+detail, task.Holder, task.CreatedBy); err != nil {
				return nil, err
			}
		}
		if _, err = u.save(ctx, main, do.Task{Acceptance: string(raw)}, "merge",
			"合并 "+strings.Join(keys, "、")+"："+reason, snapshot); err != nil {
			return nil, err
		}
		return u.result(ctx, main)
	})
}

// mergeEdges 把成员的关联都改指第一个成员，并列出需要一起改前置的外部任务。
func mergeEdges(before []edge, ids []int64) (after []edge, downstream []int64, err error) {
	main := ids[0]
	for _, e := range before {
		from, to := slices.Contains(ids, e.From), slices.Contains(ids, e.To)
		if from && to && e.Kind == linkRequires {
			return nil, nil, apperror.RuleViolation("被合并的任务之间有前置关系，不能合并")
		}
		if !from && e.Kind == linkRequires && e.To != main && !slices.Contains(downstream, e.From) {
			downstream = append(downstream, e.From)
		}
		if from {
			e.From = main
		}
		if to {
			e.To = main
		}
		if e.From != e.To && !slices.Contains(after, e) {
			after = append(after, e)
		}
	}
	return after, downstream, nil
}

func restorePoints(tasks map[int64]*entity.Task) map[int64]taskRestore {
	out := make(map[int64]taskRestore, len(tasks))
	for id, task := range tasks {
		out[id] = taskRestore{Revision: task.Revision, Stage: task.Stage, Next: task.NextStep, Acceptance: task.Acceptance}
	}
	return out
}

func sortedKeys(values map[string]int) []string {
	out := make([]string, 0, len(values))
	for key := range values {
		out = append(out, key)
	}
	slices.Sort(out)
	return out
}

func sortedIDs[T any](values map[int64]T) []int64 {
	out := make([]int64, 0, len(values))
	for id := range values {
		out = append(out, id)
	}
	slices.Sort(out)
	return out
}

// RetireTask 废止不再需要的任务。还有任务以它为前置时拒绝。
func (s *Service) RetireTask(ctx context.Context, projectID int64, in ReviewInput) (*Result, error) {
	c := call{action: "retire", requestID: in.RequestID, args: in, implicit: true}
	return s.write(ctx, projectID, access.ScopeWork, c, func(ctx context.Context, u *unit) (*Result, error) {
		reason, err := requiredText("废止理由", in.Reason, 500)
		if err != nil {
			return nil, err
		}
		task, err := u.load(ctx, in.Target)
		if err != nil {
			return nil, err
		}
		if err = u.adjustable(task, false); err != nil {
			return nil, err
		}
		links, err := u.edges(ctx, []int64{task.Id})
		if err != nil {
			return nil, err
		}
		for _, e := range links {
			if e.Kind == linkRequires && e.To == task.Id {
				return nil, apperror.RuleViolation("还有任务以 %s 为前置，请先调整", task.Key)
			}
		}
		snapshot := linkSnapshot{
			IDs: []int64{task.Id}, Before: links, After: links, Tasks: restorePoints(map[int64]*entity.Task{task.Id: task}),
		}
		seq, err := u.save(ctx, task, do.Task{Stage: stageRetired, NextStep: "废止：" + reason}, "retire", reason, snapshot)
		if err != nil {
			return nil, err
		}
		if err = u.notify(ctx, seq, "任务已废止："+task.Title, task.CreatedBy, task.Holder); err != nil {
			return nil, err
		}
		return u.result(ctx, task)
	})
}

type UndoInput struct {
	Target
	Seq    int64  `json:"seq"`
	Reason string `json:"reason"`
}

// UndoLink 撤销一次合并或废止。涉及的任务之后有任何变化就拒绝，避免覆盖新的工作。
func (s *Service) UndoLink(ctx context.Context, projectID int64, in UndoInput) (*Result, error) {
	c := call{action: "undo", requestID: in.RequestID, args: in, implicit: true}
	return s.write(ctx, projectID, access.ScopeWork, c, func(ctx context.Context, u *unit) (*Result, error) {
		reason, err := requiredText("撤销理由", in.Reason, 500)
		if err != nil {
			return nil, err
		}
		task, err := u.find(ctx, in.Key)
		if err != nil {
			return nil, err
		}
		var event *entity.Event
		if err = dao.Event.Ctx(ctx).Where(do.Event{ProjectId: u.project.Id, Seq: in.Seq, TaskId: task.Id}).
			WhereIn(dao.Event.Columns().Action, []string{"merge", "retire"}).Scan(&event); err != nil {
			return nil, gerror.Wrap(err, "load undo event")
		}
		if event == nil {
			return nil, apperror.NotFound("%s 没有序号为 %d 的合并或废止记录", task.Key, in.Seq)
		}
		if event.Actor != u.actor.Ref && !u.actor.Can(access.ScopeManage) {
			return nil, apperror.Forbidden("只有原操作者或管理者能撤销")
		}
		var snapshot linkSnapshot
		if err = json.Unmarshal([]byte(event.Data), &snapshot); err != nil {
			return nil, gerror.Wrap(err, "decode undo snapshot")
		}
		if in.Revision != task.Revision {
			return nil, apperror.Conflict("%s 已被修改，最新修订是 %d", task.Key, task.Revision)
		}
		touched := map[int64]*entity.Task{}
		for _, id := range sortedIDs(snapshot.Tasks) {
			member := &entity.Task{}
			if err = dao.Task.Ctx(ctx).Where(dao.Task.Columns().Id, id).Scan(member); err != nil {
				return nil, gerror.Wrap(err, "load undo member")
			}
			if member.Revision != snapshot.Tasks[id].Revision+1 {
				return nil, apperror.Conflict("%s 之后又有变化，不能撤销", member.Key)
			}
			touched[id] = member
		}
		current, err := u.edges(ctx, snapshot.IDs)
		if err != nil {
			return nil, err
		}
		if !sameEdges(current, snapshot.After) {
			return nil, apperror.Conflict("关联之后又有变化，不能撤销")
		}
		if err = u.replaceEdges(ctx, current, snapshot.Before); err != nil {
			return nil, err
		}
		detail := fmt.Sprintf("撤销第 %d 条记录：%s", in.Seq, reason)
		for _, id := range sortedIDs(touched) {
			old := snapshot.Tasks[id]
			if _, err = u.save(ctx, touched[id], do.Task{Stage: old.Stage, NextStep: old.Next, Acceptance: old.Acceptance},
				"undo", detail, nil); err != nil {
				return nil, err
			}
		}
		return u.result(ctx, touched[task.Id])
	})
}

func sameEdges(a, b []edge) bool {
	return len(a) == len(b) && !slices.ContainsFunc(a, func(e edge) bool { return !slices.Contains(b, e) })
}

type CoverInput struct {
	Target
	ClaimID  string   `json:"claimId"`
	Other    Target   `json:"other"`
	Done     string   `json:"done"`
	Next     string   `json:"next"`
	Evidence Evidence `json:"evidence"`
}

// CoverTask 记录手上的工作顺带完成了另一个任务的一部分，附证据和剩余工作，不替对方验收。
func (s *Service) CoverTask(ctx context.Context, projectID int64, in CoverInput) (*Result, error) {
	c := call{action: "cover", requestID: in.RequestID, args: in, implicit: true}
	return s.write(ctx, projectID, access.ScopeWork, c, func(ctx context.Context, u *unit) (*Result, error) {
		note := NoteInput{Done: in.Done, Next: in.Next, Evidence: []Evidence{in.Evidence}}
		if err := note.normalize(); err != nil {
			return nil, err
		}
		if note.Done == "" || note.Next == "" {
			return nil, apperror.InvalidInput("请填写已覆盖的内容和剩余工作")
		}
		task, _, err := u.own(ctx, in.Target, in.ClaimID)
		if err != nil {
			return nil, err
		}
		other, err := u.load(ctx, in.Other)
		if err != nil {
			return nil, err
		}
		if other.Id == task.Id {
			return nil, apperror.InvalidInput("请填写另一个任务")
		}
		if err = u.adjustable(other, true); err != nil {
			return nil, err
		}
		detail := fmt.Sprintf("%s 已覆盖：%s。剩余：%s", task.Key, note.Done, note.Next)
		seq, err := u.save(ctx, other, do.Task{NextStep: note.Next}, "cover_member", detail, nil)
		if err != nil {
			return nil, err
		}
		if err = u.note(ctx, other, seq, note); err != nil {
			return nil, err
		}
		if err = u.notify(ctx, seq, detail, u.activeHolder(other), other.CreatedBy); err != nil {
			return nil, err
		}
		if _, err = u.save(ctx, task, do.Task{}, "cover", "覆盖 "+other.Key+"："+note.Done, nil); err != nil {
			return nil, err
		}
		return u.result(ctx, task)
	})
}
