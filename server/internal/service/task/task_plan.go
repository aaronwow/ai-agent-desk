package task

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/gogf/gf/v2/errors/gerror"

	"gandi.icu/agent-desk/internal/dao"
	"gandi.icu/agent-desk/internal/model/do"
	"gandi.icu/agent-desk/internal/model/entity"
	"gandi.icu/agent-desk/internal/service/access"
	"gandi.icu/agent-desk/utility/apperror"
)

const tierNone = "none"

var (
	groupPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{1,30}$`)
	tiers        = []string{"P0", "P1", "P2", "P3"}
	levels       = []string{"easy", "split", "hard"}
)

type PlanGroup struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Rank  int    `json:"rank"`
	Goal  string `json:"goal"`
}

// PlanItem 设置一个任务的优先级或难度。Tier 为 none 时撤下排序，留空时只改难度。
type PlanItem struct {
	Key       string `json:"key"`
	Tier      string `json:"tier"`
	Group     string `json:"group"`
	Reason    string `json:"reason"`
	Position  *int   `json:"position"`
	Level     string `json:"level"`
	LevelNote string `json:"levelNote"`
}

type PlanInput struct {
	Groups    []PlanGroup `json:"groups"`
	Tasks     []PlanItem  `json:"tasks"`
	RequestID string      `json:"-"`
}

type PlanResult struct {
	Groups  int   `json:"groups"`
	Changed int   `json:"changed"`
	Seq     int64 `json:"seq"`
}

// PlanTasks 一次提交分组和多项优先级，全部成功或全部不动。
// 排序不改任务的修订号，正在做的人不受影响。
func (s *Service) PlanTasks(ctx context.Context, projectID int64, in PlanInput) (*PlanResult, error) {
	out := &PlanResult{Groups: len(in.Groups)}
	result, err := s.write(ctx, projectID, access.ScopeManage, call{action: "plan", requestID: in.RequestID, args: in},
		func(ctx context.Context, u *unit) (*Result, error) {
			for _, group := range in.Groups {
				if err := u.putGroup(ctx, group); err != nil {
					return nil, err
				}
			}
			seen := map[int64]bool{}
			for _, item := range in.Tasks {
				task, err := u.find(ctx, item.Key)
				if err != nil {
					return nil, err
				}
				if seen[task.Id] {
					return nil, apperror.InvalidInput("计划内任务重复 %s", task.Key)
				}
				seen[task.Id] = true
				changed, err := u.rank(ctx, task, item)
				if err != nil {
					return nil, err
				}
				if changed {
					out.Changed++
				}
			}
			return &Result{Batch: out.Changed, Seq: u.project.EventSeq}, nil
		})
	if err != nil {
		return nil, err
	}
	out.Changed, out.Seq = result.Batch, result.Seq
	return out, nil
}

func (u *unit) putGroup(ctx context.Context, group PlanGroup) error {
	if !groupPattern.MatchString(group.Key) {
		return apperror.InvalidInput("分组编号须为小写英文、数字和短横线")
	}
	title, err := requiredText("分组名称", group.Title, 100)
	if err != nil {
		return err
	}
	goal, err := requiredText("分组目标", group.Goal, 1000)
	if err != nil {
		return err
	}
	var (
		columns = dao.TaskGroup.Columns()
		old     *entity.TaskGroup
	)
	if err = dao.TaskGroup.Ctx(ctx).Where(columns.ProjectId, u.project.Id).Where(columns.Key, group.Key).Scan(&old); err != nil {
		return gerror.Wrap(err, "load group")
	}
	record := do.TaskGroup{Title: title, Rank: group.Rank, Goal: goal}
	switch {
	case old == nil:
		record.ProjectId, record.Key = u.project.Id, group.Key
		_, err = dao.TaskGroup.Ctx(ctx).Data(record).Insert()
	case old.Title == title && old.Rank == group.Rank && old.Goal == goal:
		return nil
	default:
		_, err = dao.TaskGroup.Ctx(ctx).Where(columns.ProjectId, u.project.Id).Where(columns.Key, group.Key).Data(record).Update()
	}
	if err != nil {
		return gerror.Wrap(err, "save group")
	}
	_, err = u.event(ctx, nil, "group", fmt.Sprintf("分组 %s，次序 %d", title, group.Rank), map[string]any{"key": group.Key})
	return err
}

func (u *unit) rank(ctx context.Context, task *entity.Task, item PlanItem) (bool, error) {
	if hidden(task) {
		return false, apperror.RuleViolation("%s 已合并或废止", task.Key)
	}
	var (
		change  do.Task
		details []string
	)
	if item.Tier != "" {
		reason, err := requiredText("排序依据", item.Reason, 500)
		if err != nil {
			return false, err
		}
		position := 50
		if item.Position != nil {
			position = *item.Position
		}
		if position < 0 || position > 999 {
			return false, apperror.InvalidInput("组内次序须为 0 到 999")
		}
		tier, group := item.Tier, item.Group
		switch {
		case tier == tierNone:
			tier, group, position = "", "", 50
		case !slices.Contains(tiers, tier):
			return false, apperror.InvalidInput("优先级须为 P0、P1、P2、P3 或 none")
		}
		if group != "" {
			count, err := dao.TaskGroup.Ctx(ctx).Where(do.TaskGroup{ProjectId: u.project.Id, Key: group}).Count()
			if err != nil {
				return false, gerror.Wrap(err, "check group")
			}
			if count == 0 {
				return false, apperror.InvalidInput("没有分组 %s", group)
			}
		}
		if task.Tier != tier || task.GroupKey != group || task.Position != position || task.PriorityReason != reason {
			change = do.Task{Tier: orNull(tier), GroupKey: orNull(group), Position: position, PriorityReason: reason}
			details = append(details, strings.TrimSpace(item.Tier+" "+group)+"："+reason)
		}
	}
	if item.Level != "" {
		if !slices.Contains(levels, item.Level) {
			return false, apperror.InvalidInput("难度须为 easy、split 或 hard")
		}
		note, err := text("分工说明", item.LevelNote, 500)
		if err != nil {
			return false, err
		}
		if task.Level != item.Level || task.LevelNote != note {
			change.Level, change.LevelNote = item.Level, note
			details = append(details, "难度 "+item.Level)
		}
	}
	if item.Tier == "" && item.Level == "" {
		return false, apperror.InvalidInput("%s 没有写优先级或难度", task.Key)
	}
	if len(details) == 0 {
		return false, nil
	}
	if _, err := dao.Task.Ctx(ctx).Where(dao.Task.Columns().Id, task.Id).Data(change).Update(); err != nil {
		return false, gerror.Wrap(err, "save priority")
	}
	_, err := u.event(ctx, task, "plan", strings.Join(details, "，"), nil)
	return true, err
}

func orNull(value string) any {
	if value == "" {
		return null
	}
	return value
}

type ShiftItem struct {
	Key    string `json:"key"`
	Reason string `json:"reason"`
}

type ShiftInput struct {
	Paused    bool        `json:"paused"`
	Tasks     []ShiftItem `json:"tasks"`
	RequestID string      `json:"-"`
}

// ShiftTasks 批量暂停或恢复没人在手的任务。状态变化，所以修订号也变。
func (s *Service) ShiftTasks(ctx context.Context, projectID int64, in ShiftInput) (*PlanResult, error) {
	action := "resume"
	if in.Paused {
		action = "pause"
	}
	result, err := s.write(ctx, projectID, access.ScopeManage, call{action: action, requestID: in.RequestID, args: in},
		func(ctx context.Context, u *unit) (*Result, error) {
			if len(in.Tasks) == 0 {
				return nil, apperror.InvalidInput("请填写任务")
			}
			seen := map[int64]bool{}
			for _, item := range in.Tasks {
				reason, err := requiredText("理由", item.Reason, 500)
				if err != nil {
					return nil, err
				}
				task, err := u.find(ctx, item.Key)
				if err != nil {
					return nil, err
				}
				if seen[task.Id] {
					return nil, apperror.InvalidInput("任务重复 %s", task.Key)
				}
				seen[task.Id] = true
				if !slices.Contains([]string{stageIdle, stageStopped, stageBlocked}, task.Stage) || task.Status == statusDone {
					return nil, apperror.RuleViolation("%s %s，不能暂停或恢复", task.Key, stageLabel(task.Stage))
				}
				if (task.Status == statusPaused) == in.Paused {
					return nil, apperror.RuleViolation("%s 的暂停状态没有变化", task.Key)
				}
				status := statusPaused
				if !in.Paused {
					status = statusDoing
					switch task.Stage {
					case stageIdle:
						status = statusTodo
					case stageBlocked:
						status = statusBlocked
					}
				}
				if _, err = u.save(ctx, task, do.Task{Status: status}, action, reason, nil); err != nil {
					return nil, err
				}
			}
			return &Result{Batch: len(in.Tasks), Seq: u.project.EventSeq}, nil
		})
	if err != nil {
		return nil, err
	}
	return &PlanResult{Changed: result.Batch, Seq: result.Seq}, nil
}
