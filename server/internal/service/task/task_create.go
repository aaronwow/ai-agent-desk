package task

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/os/gtime"

	"gandi.icu/agent-desk/internal/dao"
	"gandi.icu/agent-desk/internal/model/do"
	"gandi.icu/agent-desk/internal/model/entity"
	"gandi.icu/agent-desk/internal/service/access"
	"gandi.icu/agent-desk/utility/apperror"
)

// NewTask 是新任务的内容，新建和拆分共用。
type NewTask struct {
	Key        string            `json:"key"`
	Title      string            `json:"title"`
	Goal       string            `json:"goal"`
	Acceptance []string          `json:"acceptance"`
	Next       string            `json:"next"`
	DueOn      string            `json:"dueOn"`
	Fields     map[string]string `json:"fields"`
	Requires   []string          `json:"requires"`
	Related    []string          `json:"related"`
}

type CreateTaskInput struct {
	NewTask
	RequestID string `json:"-"`
}

func (s *Service) CreateTask(ctx context.Context, projectID int64, in CreateTaskInput) (*Result, error) {
	c := call{action: "create", requestID: in.RequestID, args: in}
	return s.write(ctx, projectID, access.ScopeWork, c, func(ctx context.Context, u *unit) (*Result, error) {
		task, err := u.create(ctx, in.NewTask)
		if err != nil {
			return nil, err
		}
		return u.result(ctx, task)
	})
}

func criteria(values []string) (string, error) {
	out := []string{}
	for _, value := range values {
		value, err := text("验收条件", value, 1000)
		if err != nil {
			return "", err
		}
		if value != "" {
			out = append(out, value)
		}
	}
	if len(out) > 50 {
		return "", apperror.InvalidInput("验收条件最多 50 条")
	}
	raw, err := json.Marshal(out)
	return string(raw), gerror.Wrap(err, "encode acceptance")
}

func dueDate(value string) (*gtime.Time, error) {
	day, err := time.Parse(time.DateOnly, value)
	if err != nil {
		return nil, apperror.InvalidInput("日期 %s 无效，请写成 2026-01-31", value)
	}
	return gtime.New(day), nil
}

func (u *unit) create(ctx context.Context, in NewTask) (*entity.Task, error) {
	title, err := requiredText("标题", in.Title, 200)
	if err != nil {
		return nil, err
	}
	goal, err := text("说明", in.Goal, 10000)
	if err != nil {
		return nil, err
	}
	next, err := text("下一步", in.Next, 2000)
	if err != nil {
		return nil, err
	}
	acceptance, err := criteria(in.Acceptance)
	if err != nil {
		return nil, err
	}
	record := do.Task{
		ProjectId: u.project.Id, Title: title, Goal: goal, NextStep: next, Acceptance: acceptance, CreatedBy: u.actor.Ref,
	}
	if in.DueOn != "" {
		if record.DueOn, err = dueDate(in.DueOn); err != nil {
			return nil, err
		}
	}
	if len(in.Fields) > 0 {
		raw, err := json.Marshal(in.Fields)
		if err != nil {
			return nil, gerror.Wrap(err, "encode fields")
		}
		if len(raw) > 20000 {
			return nil, apperror.InvalidInput("附加字段内容过多")
		}
		record.Fields = string(raw)
	}
	exists := func(key string) (bool, error) {
		count, err := dao.Task.Ctx(ctx).Where(dao.Task.Columns().ProjectId, u.project.Id).
			Where("upper(key) = ?", strings.ToUpper(key)).Count()
		return count > 0, gerror.Wrap(err, "check task key")
	}
	key := strings.TrimSpace(in.Key)
	if key != "" {
		if !keyPattern.MatchString(key) {
			return nil, apperror.InvalidInput("编号只能用英文、数字和短横线，最多 40 位")
		}
		taken, err := exists(key)
		if err != nil {
			return nil, err
		}
		if taken {
			return nil, apperror.Conflict("编号 %s 已存在", key)
		}
	}
	// 自动编号跳过已被手工占用的号码。
	for key == "" {
		u.project.TaskSeq++
		candidate := fmt.Sprintf("%s-%d", u.project.Key, u.project.TaskSeq)
		taken, err := exists(candidate)
		if err != nil {
			return nil, err
		}
		if !taken {
			key = candidate
		}
	}
	record.Key = key
	if _, err = dao.Task.Ctx(ctx).Data(record).Insert(); err != nil {
		return nil, gerror.Wrap(err, "create task")
	}
	task, err := u.find(ctx, key)
	if err != nil {
		return nil, err
	}
	for _, link := range []struct {
		kind string
		keys []string
	}{{linkRequires, in.Requires}, {linkRelated, in.Related}} {
		for _, other := range link.keys {
			if err = u.link(ctx, task, other, link.kind); err != nil {
				return nil, err
			}
		}
	}
	_, err = u.event(ctx, task, "create", title, nil)
	return task, err
}

type EditTaskInput struct {
	Target
	Title      *string            `json:"title"`
	Goal       *string            `json:"goal"`
	Acceptance *[]string          `json:"acceptance"`
	Next       *string            `json:"next"`
	DueOn      *string            `json:"dueOn"` // 空字符串表示清除
	Fields     *map[string]string `json:"fields"`
}

// EditTask 修改任务内容。验收条件和说明在派出后不能改；AI 只能补录空缺的验收条件，不能改写已有的，
// 以免执行者放宽自己的标准。
func (s *Service) EditTask(ctx context.Context, projectID int64, in EditTaskInput) (*Result, error) {
	c := call{action: "edit", requestID: in.RequestID, args: in, implicit: true}
	return s.write(ctx, projectID, access.ScopeWork, c, func(ctx context.Context, u *unit) (*Result, error) {
		task, err := u.load(ctx, in.Target)
		if err != nil {
			return nil, err
		}
		var (
			change  do.Task
			before  = map[string]any{}
			changed []string
		)
		mark := func(name, label string, old any) {
			before[name], changed = old, append(changed, label)
		}
		if in.Goal != nil || in.Acceptance != nil {
			switch task.Stage {
			case stageIdle, stageStopped, stageBlocked:
			default:
				return nil, apperror.RuleViolation("%s %s，说明和验收条件不能改", task.Key, stageLabel(task.Stage))
			}
		}
		if in.Title != nil {
			if change.Title, err = requiredText("标题", *in.Title, 200); err != nil {
				return nil, err
			}
			mark("title", "标题", task.Title)
		}
		if in.Goal != nil {
			if change.Goal, err = text("说明", *in.Goal, 10000); err != nil {
				return nil, err
			}
			mark("goal", "说明", task.Goal)
		}
		if in.Acceptance != nil {
			value, err := criteria(*in.Acceptance)
			if err != nil {
				return nil, err
			}
			if u.actor.IsAgent() && task.Acceptance != "[]" {
				return nil, apperror.Forbidden("已有验收条件，AI 不能改写，请让真人修改")
			}
			if value == "[]" {
				return nil, apperror.InvalidInput("验收条件不能为空")
			}
			change.Acceptance = value
			mark("acceptance", "验收条件", json.RawMessage(task.Acceptance))
		}
		if in.Next != nil {
			if change.NextStep, err = text("下一步", *in.Next, 2000); err != nil {
				return nil, err
			}
			mark("next", "下一步", task.NextStep)
		}
		if in.Fields != nil {
			raw, err := json.Marshal(*in.Fields)
			if err != nil {
				return nil, gerror.Wrap(err, "encode fields")
			}
			if len(raw) > 20000 {
				return nil, apperror.InvalidInput("附加字段内容过多")
			}
			if *in.Fields == nil {
				raw = []byte("{}")
			}
			change.Fields = string(raw)
			mark("fields", "附加字段", json.RawMessage(task.Fields))
		}
		if in.DueOn != nil {
			old := ""
			if task.DueOn != nil {
				old = task.DueOn.Format("Y-m-d")
			}
			mark("dueOn", "截止日期", old)
			if *in.DueOn != "" {
				if change.DueOn, err = dueDate(*in.DueOn); err != nil {
					return nil, err
				}
			} else if err = u.clearDue(ctx, task); err != nil {
				return nil, err
			}
		}
		if len(changed) == 0 {
			return nil, apperror.InvalidInput("没有要修改的内容")
		}
		seq, err := u.save(ctx, task, change, "edit", "修改"+strings.Join(changed, "、"), map[string]any{"before": before})
		if err != nil {
			return nil, err
		}
		if err = u.notify(ctx, seq, "任务内容有修改："+task.Title, u.activeHolder(task)); err != nil {
			return nil, err
		}
		return u.result(ctx, task)
	})
}

func (u *unit) activeHolder(task *entity.Task) string {
	if task.Stage == stageRunning || task.Stage == stageOffered {
		return task.Holder
	}
	return ""
}
