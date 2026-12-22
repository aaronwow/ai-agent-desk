package mcpserver

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"gandi.icu/agent-desk/internal/service/task"
	"gandi.icu/agent-desk/utility/apperror"
)

type target struct {
	Key      string `json:"key" jsonschema:"任务编号"`
	Revision int    `json:"revision" jsonschema:"你依据的修订号"`
}

func (t target) to() task.Target { return task.Target{Key: t.Key, Revision: t.Revision} }

type evidence struct {
	Kind    string `json:"kind,omitempty" jsonschema:"file（默认）、link、commit、test 或 other"`
	Ref     string `json:"ref" jsonschema:"文件路径和行号、链接、提交号或测试命令与结果"`
	Purpose string `json:"purpose,omitempty" jsonschema:"说明什么"`
	Digest  string `json:"digest,omitempty" jsonschema:"文件的 SHA256，可选"`
}

func (e evidence) to() task.Evidence {
	return task.Evidence{Kind: e.Kind, Ref: e.Ref, Purpose: e.Purpose, Digest: e.Digest}
}

type newTask struct {
	Title      string            `json:"title" jsonschema:"一句话写清要做什么"`
	Goal       string            `json:"goal,omitempty" jsonschema:"背景和要求"`
	Acceptance []string          `json:"acceptance,omitempty" jsonschema:"验收条件，每条可单独核对"`
	Key        string            `json:"key,omitempty" jsonschema:"自定编号，不填自动生成"`
	Next       string            `json:"next,omitempty" jsonschema:"第一步做什么"`
	DueOn      string            `json:"due_on,omitempty" jsonschema:"截止日期，如 2026-01-31"`
	Fields     map[string]string `json:"fields,omitempty" jsonschema:"附加信息"`
	Requires   []string          `json:"requires,omitempty" jsonschema:"前置任务编号，完成前不能领取"`
	Related    []string          `json:"related,omitempty" jsonschema:"关联任务编号"`
}

func (n newTask) to() task.NewTask {
	return task.NewTask{Key: n.Key, Title: n.Title, Goal: n.Goal, Acceptance: n.Acceptance, Next: n.Next, DueOn: n.DueOn,
		Fields: n.Fields, Requires: n.Requires, Related: n.Related}
}

type createInput struct {
	newTask
	RequestID string `json:"request_id,omitempty" jsonschema:"幂等键，重试时带同一个值不会重复新建"`
}

type editInput struct {
	target
	Title      *string            `json:"title,omitempty"`
	Goal       *string            `json:"goal,omitempty"`
	Acceptance *[]string          `json:"acceptance,omitempty" jsonschema:"只能补录空缺的验收条件，不能改写已有的"`
	Next       *string            `json:"next,omitempty"`
	DueOn      *string            `json:"due_on,omitempty" jsonschema:"空字符串表示清除"`
	Fields     *map[string]string `json:"fields,omitempty" jsonschema:"整体替换附加信息"`
}

type groupMember struct {
	Revision  int      `json:"revision"`
	Resources []string `json:"resources"`
}

type claimInput struct {
	target
	Resources []string               `json:"resources,omitempty" jsonschema:"要改的东西，如 file:src/a.go、theme:staging。只查资料写 task:编号。占整个目录写 !目录。领取分配给你的任务时不填"`
	Others    map[string]groupMember `json:"others,omitempty" jsonschema:"必须一起改的其他任务，编号对应修订和资源，全部成功才算领取"`
	Reason    string                 `json:"reason,omitempty" jsonschema:"一起领取的理由，填了 others 时必填"`
}

type noteInput struct {
	target
	ClaimID  string     `json:"claim_id" jsonschema:"领取时返回的编号"`
	Done     string     `json:"done" jsonschema:"已完成什么"`
	Next     string     `json:"next,omitempty" jsonschema:"下一步，交接时必填"`
	Why      string     `json:"why,omitempty" jsonschema:"关键决定的原因"`
	Version  string     `json:"version,omitempty" jsonschema:"对应的版本或提交"`
	Blocked  string     `json:"blocked,omitempty" jsonschema:"缺口或卡点"`
	Evidence []evidence `json:"evidence,omitempty" jsonschema:"证据，交付时至少一条"`
}

func (n noteInput) to() task.NoteInput {
	out := task.NoteInput{Target: n.target.to(), ClaimID: n.ClaimID, Done: n.Done, Next: n.Next, Why: n.Why, Version: n.Version, Blocked: n.Blocked}
	for _, e := range n.Evidence {
		out.Evidence = append(out.Evidence, e.to())
	}
	return out
}

type handoffInput struct {
	noteInput
	IsBlocked bool `json:"is_blocked,omitempty" jsonschema:"因外部原因做不下去时为 true，并填写 blocked"`
}

type adjustInput struct {
	target
	ClaimID string   `json:"claim_id"`
	Add     []string `json:"add,omitempty"`
	Drop    []string `json:"drop,omitempty"`
}

type offerInput struct {
	target
	To        string   `json:"to,omitempty" jsonschema:"对方的编号，如 agent:12 或 user:3"`
	Resources []string `json:"resources,omitempty"`
	Cancel    bool     `json:"cancel,omitempty" jsonschema:"为 true 时撤回还没被领取的分配"`
	Reason    string   `json:"reason,omitempty"`
}

type organizeInput struct {
	target
	Action     string         `json:"action" jsonschema:"require 加前置、relate 加关联、unlink 去掉关联、split 拆分、merge 合并、retire 废止、undo 撤销合并或废止、cover 手上的工作顺带完成了另一任务的一部分"`
	Reason     string         `json:"reason,omitempty"`
	Other      string         `json:"other,omitempty" jsonschema:"require、relate、unlink、cover 的另一个任务"`
	Kind       string         `json:"kind,omitempty" jsonschema:"unlink 时为 requires 或 related"`
	Children   []newTask      `json:"children,omitempty" jsonschema:"split 的子任务"`
	Sources    map[string]int `json:"sources,omitempty" jsonschema:"merge 被合并的任务，编号对应修订"`
	Downstream map[string]int `json:"downstream,omitempty" jsonschema:"merge 时以来源为前置的任务，编号对应修订"`
	Seq        int64          `json:"seq,omitempty" jsonschema:"undo 要撤销的记录序号"`
	ClaimID    string         `json:"claim_id,omitempty" jsonschema:"cover 时必填"`
	OtherRev   int            `json:"other_revision,omitempty" jsonschema:"cover 时必填"`
	Done       string         `json:"done,omitempty" jsonschema:"cover 已覆盖的内容"`
	Next       string         `json:"next,omitempty" jsonschema:"cover 剩余工作"`
	Evidence   *evidence      `json:"evidence,omitempty" jsonschema:"cover 的证据"`
}

func line(result *task.Result, err error) (string, error) {
	if err != nil {
		return "", err
	}
	return resultLine(result), nil
}

func (s *Server) registerWork(server *mcp.Server) {
	tool(server, "create_task", "新建任务。先用 search 查重。", false,
		func(ctx context.Context, projectID int64, in createInput) (string, error) {
			return line(s.tasks.CreateTask(ctx, projectID, task.CreateTaskInput{NewTask: in.newTask.to(), RequestID: in.RequestID}))
		})
	tool(server, "edit_task", "修改任务内容，只填要改的项。说明和验收条件在有人做时不能改。", false,
		func(ctx context.Context, projectID int64, in editInput) (string, error) {
			return line(s.tasks.EditTask(ctx, projectID, task.EditTaskInput{Target: in.target.to(), Title: in.Title, Goal: in.Goal,
				Acceptance: in.Acceptance, Next: in.Next, DueOn: in.DueOn, Fields: in.Fields}))
		})
	tool(server, "claim", "领取任务并占用资源，成功才能开始改。返回 claim_id，后续写入要用。", false,
		func(ctx context.Context, projectID int64, in claimInput) (string, error) {
			if len(in.Others) == 0 {
				return line(s.tasks.ClaimTask(ctx, projectID, task.ClaimInput{Target: in.target.to(), Resources: in.Resources}))
			}
			group := task.ClaimGroupInput{Target: in.target.to(), Resources: in.Resources, Reason: in.Reason, Others: map[string]task.GroupMember{}}
			for key, member := range in.Others {
				group.Others[key] = task.GroupMember{Revision: member.Revision, Resources: member.Resources}
			}
			return line(s.tasks.ClaimGroup(ctx, projectID, group))
		})
	tool(server, "checkpoint", "记录进展，继续持有任务并续期。", false,
		func(ctx context.Context, projectID int64, in noteInput) (string, error) {
			return line(s.tasks.CheckpointTask(ctx, projectID, in.to()))
		})
	tool(server, "adjust_locks", "在手任务增加或提前释放占用的资源。改动范围外的东西前先增加。", false,
		func(ctx context.Context, projectID int64, in adjustInput) (string, error) {
			return line(s.tasks.AdjustLocks(ctx, projectID, task.AdjustLocksInput{Target: in.target.to(), ClaimID: in.ClaimID, Add: in.Add, Drop: in.Drop}))
		})
	tool(server, "finish", "交付并等待别人验收，至少一条证据。资源随即释放，之后不要再改。", false,
		func(ctx context.Context, projectID int64, in noteInput) (string, error) {
			return line(s.tasks.FinishTask(ctx, projectID, in.to()))
		})
	tool(server, "handoff", "停手交接并释放资源，写清已完成和下一步。做不下去时设 is_blocked。", false,
		func(ctx context.Context, projectID int64, in handoffInput) (string, error) {
			if in.IsBlocked {
				return line(s.tasks.BlockTask(ctx, projectID, in.noteInput.to()))
			}
			return line(s.tasks.HandoffTask(ctx, projectID, in.noteInput.to()))
		})
	tool(server, "offer", "把任务分配给另一个 AI 或同事并替对方占好资源，或撤回分配。", false,
		func(ctx context.Context, projectID int64, in offerInput) (string, error) {
			if in.Cancel {
				return line(s.tasks.CancelOffer(ctx, projectID, task.CancelOfferInput{Target: in.target.to(), Reason: in.Reason}))
			}
			return line(s.tasks.OfferTask(ctx, projectID, task.OfferInput{Target: in.target.to(), To: in.To, Resources: in.Resources}))
		})
	tool(server, "organize", "整理任务之间的关系：前置、关联、拆分、合并、废止、撤销。", false, s.organize)
}

func (s *Server) organize(ctx context.Context, projectID int64, in organizeInput) (string, error) {
	at := in.target.to()
	switch in.Action {
	case "require", "relate":
		kind := map[string]string{"require": "requires", "relate": "related"}[in.Action]
		return line(s.tasks.LinkTasks(ctx, projectID, task.LinkInput{Target: at, Other: in.Other, Kind: kind, Reason: in.Reason}))
	case "unlink":
		return line(s.tasks.LinkTasks(ctx, projectID, task.LinkInput{Target: at, Other: in.Other, Kind: in.Kind, Remove: true, Reason: in.Reason}))
	case "split":
		split := task.SplitInput{Target: at, Reason: in.Reason}
		for _, child := range in.Children {
			split.Children = append(split.Children, child.to())
		}
		return line(s.tasks.SplitTask(ctx, projectID, split))
	case "merge":
		return withSeq(s.tasks.MergeTasks(ctx, projectID, task.MergeInput{Target: at, Sources: in.Sources, Downstream: in.Downstream, Reason: in.Reason}))
	case "retire":
		return withSeq(s.tasks.RetireTask(ctx, projectID, task.ReviewInput{Target: at, Reason: in.Reason}))
	case "undo":
		return line(s.tasks.UndoLink(ctx, projectID, task.UndoInput{Target: at, Seq: in.Seq, Reason: in.Reason}))
	case "cover":
		if in.Evidence == nil {
			return "", apperror.InvalidInput("请填写证据")
		}
		return line(s.tasks.CoverTask(ctx, projectID, task.CoverInput{Target: at, ClaimID: in.ClaimID,
			Other: task.Target{Key: in.Other, Revision: in.OtherRev}, Done: in.Done, Next: in.Next, Evidence: in.Evidence.to()}))
	}
	return "", apperror.InvalidInput("action 须为 require、relate、unlink、split、merge、retire、undo 或 cover")
}

// withSeq 附上记录序号，撤销时要用。
func withSeq(result *task.Result, err error) (string, error) {
	text, err := line(result, err)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s · 撤销用 seq=%d", text, result.Seq), nil
}

type reviewInput struct {
	target
	Reason string `json:"reason" jsonschema:"逐条对照验收条件写依据，或写清要改什么"`
}

func (s *Server) registerReview(server *mcp.Server) {
	tool(server, "accept", "验收通过。先自己核对证据，不能验收自己的交付。", false,
		func(ctx context.Context, projectID int64, in reviewInput) (string, error) {
			return line(s.tasks.AcceptTask(ctx, projectID, task.ReviewInput{Target: in.target.to(), Reason: in.Reason}))
		})
	tool(server, "return_task", "退回修改，写清要改什么。", false,
		func(ctx context.Context, projectID int64, in reviewInput) (string, error) {
			return line(s.tasks.ReturnTask(ctx, projectID, task.ReviewInput{Target: in.target.to(), Reason: in.Reason}))
		})
}

type planGroup struct {
	Key   string `json:"key" jsonschema:"小写英文编号"`
	Title string `json:"title"`
	Rank  int    `json:"rank" jsonschema:"次序，小的先做"`
	Goal  string `json:"goal"`
}

type planItem struct {
	Key       string `json:"key"`
	Tier      string `json:"tier,omitempty" jsonschema:"P0、P1、P2、P3，none 表示撤下，留空只改难度"`
	Group     string `json:"group,omitempty"`
	Reason    string `json:"reason,omitempty" jsonschema:"排序依据，改优先级时必填"`
	Position  *int   `json:"position,omitempty" jsonschema:"组内次序 0 到 999，默认 50"`
	Level     string `json:"level,omitempty" jsonschema:"easy、split 或 hard"`
	LevelNote string `json:"level_note,omitempty" jsonschema:"分工说明"`
}

type planInput struct {
	Groups []planGroup `json:"groups,omitempty"`
	Tasks  []planItem  `json:"tasks,omitempty"`
}

type manageInput struct {
	Action string `json:"action" jsonschema:"pause 暂停、resume 恢复、release 收回失联者的占用、reopen 重新打开已验收的任务"`
	Key    string `json:"key"`
	// 暂停和恢复不需要修订号。
	Revision int    `json:"revision,omitempty" jsonschema:"release 和 reopen 必填"`
	Reason   string `json:"reason"`
}

func (s *Server) registerManage(server *mcp.Server) {
	tool(server, "plan", "一次设置分组、优先级和难度，全部成功或全部不动，不影响正在做的人。", false,
		func(ctx context.Context, projectID int64, in planInput) (string, error) {
			plan := task.PlanInput{}
			for _, group := range in.Groups {
				plan.Groups = append(plan.Groups, task.PlanGroup(group))
			}
			for _, item := range in.Tasks {
				plan.Tasks = append(plan.Tasks, task.PlanItem(item))
			}
			result, err := s.tasks.PlanTasks(ctx, projectID, plan)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("分组 %d 个，改动任务 %d 个", result.Groups, result.Changed), nil
		})
	tool(server, "manage", "管理者操作：暂停、恢复、收回占用、重新打开。", false,
		func(ctx context.Context, projectID int64, in manageInput) (string, error) {
			at := task.Target{Key: in.Key, Revision: in.Revision}
			switch in.Action {
			case "pause", "resume":
				_, err := s.tasks.ShiftTasks(ctx, projectID, task.ShiftInput{Paused: in.Action == "pause",
					Tasks: []task.ShiftItem{{Key: in.Key, Reason: in.Reason}}})
				if err != nil {
					return "", err
				}
				return strings.ToUpper(in.Key) + " 已" + map[string]string{"pause": "暂停", "resume": "恢复"}[in.Action], nil
			case "release":
				return line(s.tasks.ForceRelease(ctx, projectID, task.ForceReleaseInput{Target: at, Reason: in.Reason}))
			case "reopen":
				return line(s.tasks.ReopenTask(ctx, projectID, task.ReviewInput{Target: at, Reason: in.Reason}))
			}
			return "", apperror.InvalidInput("action 须为 pause、resume、release 或 reopen")
		})
}
