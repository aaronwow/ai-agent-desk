package task

import (
	"context"

	"gandi.icu/agent-desk/internal/model/do"
	"gandi.icu/agent-desk/internal/model/entity"
	"gandi.icu/agent-desk/internal/service/access"
	"gandi.icu/agent-desk/utility/apperror"
)

type ReviewInput struct {
	Target
	// Reason 是验收依据，或退回要改什么。
	Reason string `json:"reason"`
}

// pendingReview 读取待验收的任务。交付者本人不能处理，无论权限多大。
func (u *unit) pendingReview(ctx context.Context, target Target) (*entity.Task, error) {
	task, err := u.load(ctx, target)
	if err != nil {
		return nil, err
	}
	if task.Stage != stageReview {
		return nil, apperror.RuleViolation("%s 没有待验收的交付，当前%s", task.Key, stageLabel(task.Stage))
	}
	if task.Holder == u.actor.Ref {
		return nil, apperror.Forbidden("不能验收自己的交付，请换一个人或另一个 AI")
	}
	return task, nil
}

// AcceptTask 验收通过。
func (s *Service) AcceptTask(ctx context.Context, projectID int64, in ReviewInput) (*Result, error) {
	c := call{action: "accept", requestID: in.RequestID, args: in, implicit: true}
	return s.write(ctx, projectID, access.ScopeReview, c, func(ctx context.Context, u *unit) (*Result, error) {
		reason, err := requiredText("验收依据", in.Reason, 4000)
		if err != nil {
			return nil, err
		}
		task, err := u.pendingReview(ctx, in.Target)
		if err != nil {
			return nil, err
		}
		seq, err := u.save(ctx, task, do.Task{Stage: stageAccepted, Status: statusDone}, "accept", reason, nil)
		if err != nil {
			return nil, err
		}
		if err = u.notify(ctx, seq, "验收通过："+task.Title, task.Holder, task.CreatedBy); err != nil {
			return nil, err
		}
		if err = u.notifyDependents(ctx, seq, task, "前置任务已完成："+task.Key); err != nil {
			return nil, err
		}
		return u.result(ctx, task)
	})
}

// ReturnTask 退回修改。任务回到可领取，不自动还给原执行者。
func (s *Service) ReturnTask(ctx context.Context, projectID int64, in ReviewInput) (*Result, error) {
	c := call{action: "return", requestID: in.RequestID, args: in, implicit: true}
	return s.write(ctx, projectID, access.ScopeReview, c, func(ctx context.Context, u *unit) (*Result, error) {
		reason, err := requiredText("退回原因", in.Reason, 4000)
		if err != nil {
			return nil, err
		}
		task, err := u.pendingReview(ctx, in.Target)
		if err != nil {
			return nil, err
		}
		seq, err := u.save(ctx, task, do.Task{Stage: stageStopped, Status: statusDoing, NextStep: "按退回意见修改：" + reason},
			"return", reason, nil)
		if err != nil {
			return nil, err
		}
		if err = u.notify(ctx, seq, "被退回："+task.Title, task.Holder); err != nil {
			return nil, err
		}
		return u.result(ctx, task)
	})
}

// ReopenTask 重新打开误验收的任务，只有管理者可以。
func (s *Service) ReopenTask(ctx context.Context, projectID int64, in ReviewInput) (*Result, error) {
	c := call{action: "reopen", requestID: in.RequestID, args: in, implicit: true}
	return s.write(ctx, projectID, access.ScopeManage, c, func(ctx context.Context, u *unit) (*Result, error) {
		reason, err := requiredText("重新打开的原因", in.Reason, 2000)
		if err != nil {
			return nil, err
		}
		task, err := u.load(ctx, in.Target)
		if err != nil {
			return nil, err
		}
		if task.Stage != stageAccepted {
			return nil, apperror.RuleViolation("%s 还没有验收，不需要重新打开", task.Key)
		}
		seq, err := u.save(ctx, task, do.Task{Stage: stageStopped, Status: statusDoing}, "reopen", reason, nil)
		if err != nil {
			return nil, err
		}
		if err = u.notify(ctx, seq, "已重新打开："+task.Title, task.Holder, task.CreatedBy); err != nil {
			return nil, err
		}
		if err = u.notifyDependents(ctx, seq, task, "前置任务已重新打开："+task.Key); err != nil {
			return nil, err
		}
		return u.result(ctx, task)
	})
}
