package mcpserver

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"gandi.icu/agent-desk/internal/service/access"
	"gandi.icu/agent-desk/internal/service/task"
)

type none struct{}

type queueInput struct {
	Lane  string `json:"lane,omitempty" jsonschema:"ready 可领（默认）、review 待验收、active 在做、blocked 受阻、paused 暂停、done 完成"`
	Group string `json:"group,omitempty" jsonschema:"只看某个分组"`
	Level string `json:"level,omitempty" jsonschema:"难度 easy、split 或 hard"`
	Limit int    `json:"limit,omitempty" jsonschema:"最多几条，默认 10"`
}

type taskBriefInput struct {
	Key     string `json:"key" jsonschema:"任务编号"`
	Full    bool   `json:"full,omitempty" jsonschema:"带上全部交接和记录"`
	Related bool   `json:"related,omitempty" jsonschema:"另列可能相关或重复的任务"`
}

type searchInput struct {
	Query  string `json:"query" jsonschema:"标题、说明、下一步或证据文件里的文字"`
	Closed bool   `json:"closed,omitempty" jsonschema:"包括已合并和废止的"`
}

type inboxInput struct {
	AckUpTo int64 `json:"ack_up_to,omitempty" jsonschema:"把这个序号及之前的通知标为已读"`
}

type locksInput struct {
	Resources []string `json:"resources,omitempty" jsonschema:"只查这些资源被谁占用，例如 file:src/a.go。不填列出全部"`
}

func (s *Server) registerRead(server *mcp.Server) {
	tool(server, "project_brief", "读本 project 的规则、重点、你的权限和手上的任务。接入后先调用一次。", true,
		func(ctx context.Context, projectID int64, _ none) (string, error) {
			view, err := s.projects.GetProject(ctx, projectID)
			if err != nil {
				return "", err
			}
			actor, err := access.Authorize(ctx, projectID, access.ScopeRead)
			if err != nil {
				return "", err
			}
			ready, err := s.tasks.ListTasks(ctx, projectID, task.ListInput{Lane: "ready", PageSize: 5})
			if err != nil {
				return "", err
			}
			mine, err := s.tasks.ListTasks(ctx, projectID, task.ListInput{Mine: true, PageSize: 20})
			if err != nil {
				return "", err
			}
			inbox, err := s.tasks.ListInbox(ctx, projectID)
			if err != nil {
				return "", err
			}
			var b strings.Builder
			fmt.Fprintf(&b, "%s（%s）\n你是 %s（%s），权限 %s\n", view.Name, view.Key, actor.Name, actor.Ref, strings.Join(actor.Scopes, "、"))
			if view.Brief != "" {
				fmt.Fprintf(&b, "规则与重点：\n%s\n", view.Brief)
			}
			fmt.Fprintf(&b, "占用时长 %d 分钟，写入或查看自己的任务会续期。\n", view.LeaseMinutes)
			if len(view.Settings.SharedPaths) > 0 {
				fmt.Fprintf(&b, "可多人同时占用的文件：%s\n", strings.Join(view.Settings.SharedPaths, " "))
			}
			fmt.Fprintf(&b, "队列：")
			for _, lane := range []string{"ready", "active", "review", "blocked", "paused", "done"} {
				fmt.Fprintf(&b, "%s %d  ", laneNames[lane], ready.Lanes[lane])
			}
			if len(mine.Items) > 0 {
				fmt.Fprintf(&b, "\n你手上：\n%s", rowLines(mine.Items))
			}
			if len(ready.Items) > 0 {
				fmt.Fprintf(&b, "\n先做：\n%s", rowLines(ready.Items))
			}
			if len(inbox) > 0 {
				fmt.Fprintf(&b, "\n未读通知 %d 条，用 inbox 查看。", len(inbox))
			}
			return b.String(), nil
		})
	tool(server, "queue", "按优先级列出任务。每行：编号 修订 队列 优先级 难度 | 标题 — 排序依据。", true,
		func(ctx context.Context, projectID int64, in queueInput) (string, error) {
			if in.Lane == "" {
				in.Lane = "ready"
			}
			if in.Limit < 1 || in.Limit > 100 {
				in.Limit = 10
			}
			list, err := s.tasks.ListTasks(ctx, projectID, task.ListInput{Lane: in.Lane, Group: in.Group, Level: in.Level, PageSize: in.Limit})
			if err != nil {
				return "", err
			}
			if list.Total == 0 {
				return "没有" + laneNames[in.Lane] + "的任务", nil
			}
			return fmt.Sprintf("共 %d 条\n%s", list.Total, rowLines(list.Items)), nil
		})
	tool(server, "task_brief", "看一个任务的要求、验收条件、前置、占用和最近交接。查看自己在做的任务会续期。", false,
		func(ctx context.Context, projectID int64, in taskBriefInput) (string, error) {
			detail, err := s.tasks.GetTask(ctx, projectID, in.Key)
			if err != nil {
				return "", err
			}
			if detail.IsMine {
				if err = s.tasks.RenewLease(ctx, projectID, in.Key); err != nil {
					return "", err
				}
				if detail, err = s.tasks.GetTask(ctx, projectID, in.Key); err != nil {
					return "", err
				}
			}
			out := detailText(detail, in.Full)
			if !in.Related {
				return out, nil
			}
			related, err := s.tasks.FindRelated(ctx, projectID, in.Key)
			if err != nil {
				return "", err
			}
			for _, other := range related {
				out += fmt.Sprintf("\n相关 %s r%d %s | %s — %s", other.Key, other.Revision, other.Status, other.Title, strings.Join(other.Reasons, "，"))
			}
			return out, nil
		})
	tool(server, "search", "按文字找任务，新建前先查有没有重复。", true,
		func(ctx context.Context, projectID int64, in searchInput) (string, error) {
			list, err := s.tasks.ListTasks(ctx, projectID, task.ListInput{Search: in.Query, Closed: in.Closed, PageSize: 20})
			if err != nil {
				return "", err
			}
			if list.Total == 0 {
				return "没有找到", nil
			}
			return fmt.Sprintf("共 %d 条\n%s", list.Total, rowLines(list.Items)), nil
		})
	tool(server, "inbox", "看发给你的未读通知，可同时标为已读。", false,
		func(ctx context.Context, projectID int64, in inboxInput) (string, error) {
			if in.AckUpTo > 0 {
				if _, err := s.tasks.AckInbox(ctx, projectID, in.AckUpTo, true); err != nil {
					return "", err
				}
			}
			items, err := s.tasks.ListInbox(ctx, projectID)
			if err != nil {
				return "", err
			}
			if len(items) == 0 {
				return "没有未读通知", nil
			}
			lines := make([]string, len(items))
			for i, item := range items {
				lines[i] = fmt.Sprintf("#%d %s %s（%s：%s）", item.Seq, item.TaskKey, item.Message, item.ActorName, item.Detail)
			}
			return strings.Join(lines, "\n"), nil
		})
	tool(server, "locks", "看谁在做什么、占用了哪些资源。", true,
		func(ctx context.Context, projectID int64, in locksInput) (string, error) {
			items, err := s.tasks.ListLocks(ctx, projectID, in.Resources)
			if err != nil {
				return "", err
			}
			if len(items) == 0 {
				return "没有占用", nil
			}
			lines := make([]string, len(items))
			for i, item := range items {
				lines[i] = rowLine(item.Row) + "\n  " + strings.Join(item.Resources, " ")
			}
			return strings.Join(lines, "\n"), nil
		})
}
