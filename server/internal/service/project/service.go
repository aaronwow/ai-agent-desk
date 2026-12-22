// Package project 管理 project、成员、AI 身份与令牌。
package project

import (
	"context"

	"gandi.icu/agent-desk/internal/model/entity"
	"gandi.icu/agent-desk/internal/service/access"
	"gandi.icu/agent-desk/internal/service/eventlog"
	"gandi.icu/agent-desk/internal/service/projectdb"
)

type Service struct{}

func New() *Service { return &Service{} }

// change 在 project 锁内执行并写一条事件。fn 返回的文字为空时表示没有变化，不写事件。
func change(ctx context.Context, actor access.Actor, action string, fn func(ctx context.Context, project *entity.Project) (string, error)) error {
	return projectdb.Write(ctx, actor.ProjectID, func(ctx context.Context, project *entity.Project) error {
		detail, err := fn(ctx, project)
		if err != nil || detail == "" {
			return err
		}
		if _, err = eventlog.Append(ctx, project, actor, eventlog.Entry{Action: action, Detail: detail}); err != nil {
			return err
		}
		return eventlog.Publish(ctx, project)
	})
}
