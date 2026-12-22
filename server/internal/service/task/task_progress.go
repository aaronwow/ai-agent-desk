package task

import (
	"context"

	"github.com/gogf/gf/v2/errors/gerror"

	"gandi.icu/agent-desk/internal/dao"
	"gandi.icu/agent-desk/internal/model/do"
	"gandi.icu/agent-desk/internal/model/entity"
	"gandi.icu/agent-desk/internal/service/access"
	"gandi.icu/agent-desk/utility/apperror"
)

// Evidence 是一条证据：改过的文件、链接、提交号或测试结果。平台只记录，不读取内容。
type Evidence struct {
	Kind    string `json:"kind"`
	Ref     string `json:"ref"`
	Purpose string `json:"purpose,omitempty"`
	Digest  string `json:"digest,omitempty"`
}

type NoteInput struct {
	Target
	ClaimID  string     `json:"claimId"`
	Done     string     `json:"done"`
	Next     string     `json:"next"`
	Why      string     `json:"why"`
	Version  string     `json:"version"`
	Blocked  string     `json:"blocked"`
	Evidence []Evidence `json:"evidence"`
}

func (in *NoteInput) normalize() (err error) {
	for _, field := range []struct {
		name  string
		value *string
		limit int
	}{
		{"已完成内容", &in.Done, 4000}, {"下一步", &in.Next, 2000}, {"原因", &in.Why, 4000},
		{"版本", &in.Version, 300}, {"卡点", &in.Blocked, 2000},
	} {
		if *field.value, err = text(field.name, *field.value, field.limit); err != nil {
			return err
		}
	}
	if len(in.Evidence) > 100 {
		return apperror.InvalidInput("证据最多 100 条")
	}
	for i := range in.Evidence {
		e := &in.Evidence[i]
		if e.Kind == "" {
			e.Kind = "file"
		}
		switch e.Kind {
		case "file", "link", "commit", "test", "other":
		default:
			return apperror.InvalidInput("证据类型 %s 无效，可用 file、link、commit、test、other", e.Kind)
		}
		if e.Ref, err = requiredText("证据内容", e.Ref, 1000); err != nil {
			return err
		}
		if e.Purpose, err = text("证据说明", e.Purpose, 500); err != nil {
			return err
		}
		if e.Digest, err = text("证据摘要值", e.Digest, 200); err != nil {
			return err
		}
	}
	return nil
}

func (u *unit) note(ctx context.Context, task *entity.Task, seq int64, in NoteInput) error {
	id, err := dao.WorkNote.Ctx(ctx).Data(do.WorkNote{
		ProjectId: u.project.Id, TaskId: task.Id, EventSeq: seq, Author: u.actor.Ref, Done: in.Done, Why: in.Why,
		Version: in.Version, Blocked: in.Blocked, NextStep: in.Next, CreatedAt: u.now,
	}).InsertAndGetId()
	if err != nil {
		return gerror.Wrap(err, "store note")
	}
	if len(in.Evidence) == 0 {
		return nil
	}
	rows := make([]do.Artifact, len(in.Evidence))
	for i, e := range in.Evidence {
		rows[i] = do.Artifact{
			ProjectId: u.project.Id, TaskId: task.Id, NoteId: id, Kind: e.Kind, Ref: e.Ref,
			Purpose: e.Purpose, Digest: e.Digest, CreatedAt: u.now,
		}
	}
	_, err = dao.Artifact.Ctx(ctx).Data(rows).Insert()
	return gerror.Wrap(err, "store evidence")
}

// progress 是四种在手操作的共同部分。endReason 为空表示继续持有。
func (s *Service) progress(
	ctx context.Context, projectID int64, action string, in NoteInput, check func(NoteInput) error, change do.Task, endReason, message string,
) (*Result, error) {
	c := call{action: action, requestID: in.RequestID, args: in, implicit: true}
	return s.write(ctx, projectID, access.ScopeWork, c, func(ctx context.Context, u *unit) (*Result, error) {
		if err := in.normalize(); err != nil {
			return nil, err
		}
		if in.Done == "" {
			return nil, apperror.InvalidInput("请填写已完成内容")
		}
		if err := check(in); err != nil {
			return nil, err
		}
		task, claim, err := u.own(ctx, in.Target, in.ClaimID)
		if err != nil {
			return nil, err
		}
		if in.Next != "" || endReason != "" {
			change.NextStep = in.Next
		}
		if endReason != "" {
			if err = u.closeClaim(ctx, claim, endReason); err != nil {
				return nil, err
			}
		}
		seq, err := u.save(ctx, task, change, action, in.Done, nil)
		if err != nil {
			return nil, err
		}
		if err = u.note(ctx, task, seq, in); err != nil {
			return nil, err
		}
		if message != "" {
			if err = u.notify(ctx, seq, message+"："+task.Title, claim.OfferedBy, task.CreatedBy); err != nil {
				return nil, err
			}
			if err = u.notifyDependents(ctx, seq, task, "前置任务有变化："+task.Key+" "+message); err != nil {
				return nil, err
			}
		}
		return u.result(ctx, task)
	})
}

// CheckpointTask 记录进展，继续持有。
func (s *Service) CheckpointTask(ctx context.Context, projectID int64, in NoteInput) (*Result, error) {
	return s.progress(ctx, projectID, "checkpoint", in, func(NoteInput) error { return nil }, do.Task{}, "", "")
}

// HandoffTask 停手交接，释放资源，别人可以接着领。
func (s *Service) HandoffTask(ctx context.Context, projectID int64, in NoteInput) (*Result, error) {
	return s.progress(ctx, projectID, "handoff", in, func(in NoteInput) error {
		if in.Next == "" {
			return apperror.InvalidInput("请填写下一步，让接手的人知道从哪里继续")
		}
		return nil
	}, do.Task{Stage: stageStopped, Status: statusDoing}, "handoff", "已交接")
}

// BlockTask 因外部原因做不下去，释放资源并说明卡在哪里。
func (s *Service) BlockTask(ctx context.Context, projectID int64, in NoteInput) (*Result, error) {
	return s.progress(ctx, projectID, "block", in, func(in NoteInput) error {
		if in.Blocked == "" {
			return apperror.InvalidInput("请填写卡在哪里")
		}
		return nil
	}, do.Task{Stage: stageBlocked, Status: statusBlocked}, "blocked", "遇到卡点")
}

// FinishTask 交付，等待别人验收，资源随即释放。
func (s *Service) FinishTask(ctx context.Context, projectID int64, in NoteInput) (*Result, error) {
	return s.progress(ctx, projectID, "finish", in, func(in NoteInput) error {
		if len(in.Evidence) == 0 {
			return apperror.InvalidInput("交付需要至少一条证据，例如改过的文件、提交号、测试结果或预览链接")
		}
		return nil
	}, do.Task{Stage: stageReview, Status: statusVerify}, "finished", "等待验收")
}
