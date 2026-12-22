// Package v1 是任务、领取、交付与验收的接口。写入可带 Idempotency-Key 请求头。
package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	"gandi.icu/agent-desk/internal/service/task"
)

type ListTasksReq struct {
	g.Meta    `path:"/api/v1/tasks/list" method:"post" tags:"Task" summary:"任务列表与队列"`
	ProjectId int64  `json:"projectId" v:"required"`
	Lane      string `json:"lane"`
	Status    string `json:"status"`
	Group     string `json:"group"`
	Level     string `json:"level"`
	Search    string `json:"search"`
	Mine      bool   `json:"mine"`
	Closed    bool   `json:"closed"`
	Page      int    `json:"page"`
	PageSize  int    `json:"pageSize"`
}

type ListTasksRes struct {
	*task.ListOutput
}

type GetTaskReq struct {
	g.Meta    `path:"/api/v1/tasks/get" method:"post" tags:"Task" summary:"任务详情"`
	ProjectId int64  `json:"projectId" v:"required"`
	Key       string `json:"key" v:"required"`
}

type GetTaskRes struct {
	*task.Detail
}

type FindRelatedReq struct {
	g.Meta    `path:"/api/v1/tasks/related" method:"post" tags:"Task" summary:"可能相关的任务"`
	ProjectId int64  `json:"projectId" v:"required"`
	Key       string `json:"key" v:"required"`
}

type FindRelatedRes struct {
	Items []task.Related `json:"items"`
}

type CreateTaskReq struct {
	g.Meta    `path:"/api/v1/tasks/create" method:"post" tags:"Task" summary:"新建任务"`
	ProjectId int64 `json:"projectId" v:"required"`
	task.NewTask
}

type CreateTaskRes struct {
	*task.Result
}

type EditTaskReq struct {
	g.Meta    `path:"/api/v1/tasks/edit" method:"post" tags:"Task" summary:"修改任务内容"`
	ProjectId int64 `json:"projectId" v:"required"`
	task.EditTaskInput
}

type EditTaskRes struct {
	*task.Result
}

type ClaimTaskReq struct {
	g.Meta    `path:"/api/v1/tasks/claim" method:"post" tags:"Task" summary:"领取任务并占用资源"`
	ProjectId int64 `json:"projectId" v:"required"`
	task.ClaimInput
}

type ClaimTaskRes struct {
	*task.Result
}

type ClaimGroupReq struct {
	g.Meta    `path:"/api/v1/tasks/claim-group" method:"post" tags:"Task" summary:"一次领取多个任务"`
	ProjectId int64 `json:"projectId" v:"required"`
	task.ClaimGroupInput
}

type ClaimGroupRes struct {
	*task.Result
}

type OfferTaskReq struct {
	g.Meta    `path:"/api/v1/tasks/offer" method:"post" tags:"Task" summary:"定向分配"`
	ProjectId int64 `json:"projectId" v:"required"`
	task.OfferInput
}

type OfferTaskRes struct {
	*task.Result
}

type CancelOfferReq struct {
	g.Meta    `path:"/api/v1/tasks/cancel-offer" method:"post" tags:"Task" summary:"撤回分配"`
	ProjectId int64 `json:"projectId" v:"required"`
	task.CancelOfferInput
}

type CancelOfferRes struct {
	*task.Result
}

type CheckpointTaskReq struct {
	g.Meta    `path:"/api/v1/tasks/checkpoint" method:"post" tags:"Task" summary:"记录进展"`
	ProjectId int64 `json:"projectId" v:"required"`
	task.NoteInput
}

type CheckpointTaskRes struct {
	*task.Result
}

type HandoffTaskReq struct {
	g.Meta    `path:"/api/v1/tasks/handoff" method:"post" tags:"Task" summary:"停手交接"`
	ProjectId int64 `json:"projectId" v:"required"`
	task.NoteInput
}

type HandoffTaskRes struct {
	*task.Result
}

type BlockTaskReq struct {
	g.Meta    `path:"/api/v1/tasks/block" method:"post" tags:"Task" summary:"遇到卡点"`
	ProjectId int64 `json:"projectId" v:"required"`
	task.NoteInput
}

type BlockTaskRes struct {
	*task.Result
}

type FinishTaskReq struct {
	g.Meta    `path:"/api/v1/tasks/finish" method:"post" tags:"Task" summary:"交付"`
	ProjectId int64 `json:"projectId" v:"required"`
	task.NoteInput
}

type FinishTaskRes struct {
	*task.Result
}

type AcceptTaskReq struct {
	g.Meta    `path:"/api/v1/tasks/accept" method:"post" tags:"Task" summary:"验收通过"`
	ProjectId int64 `json:"projectId" v:"required"`
	task.ReviewInput
}

type AcceptTaskRes struct {
	*task.Result
}

type ReturnTaskReq struct {
	g.Meta    `path:"/api/v1/tasks/return" method:"post" tags:"Task" summary:"退回修改"`
	ProjectId int64 `json:"projectId" v:"required"`
	task.ReviewInput
}

type ReturnTaskRes struct {
	*task.Result
}

type ReopenTaskReq struct {
	g.Meta    `path:"/api/v1/tasks/reopen" method:"post" tags:"Task" summary:"重新打开"`
	ProjectId int64 `json:"projectId" v:"required"`
	task.ReviewInput
}

type ReopenTaskRes struct {
	*task.Result
}

type AdjustLocksReq struct {
	g.Meta    `path:"/api/v1/tasks/adjust-locks" method:"post" tags:"Task" summary:"调整占用"`
	ProjectId int64 `json:"projectId" v:"required"`
	task.AdjustLocksInput
}

type AdjustLocksRes struct {
	*task.Result
}

type ForceReleaseReq struct {
	g.Meta    `path:"/api/v1/tasks/force-release" method:"post" tags:"Task" summary:"收回占用"`
	ProjectId int64 `json:"projectId" v:"required"`
	task.ForceReleaseInput
}

type ForceReleaseRes struct {
	*task.Result
}

type LinkTasksReq struct {
	g.Meta    `path:"/api/v1/tasks/link" method:"post" tags:"Task" summary:"增加或去掉关联"`
	ProjectId int64 `json:"projectId" v:"required"`
	task.LinkInput
}

type LinkTasksRes struct {
	*task.Result
}

type SplitTaskReq struct {
	g.Meta    `path:"/api/v1/tasks/split" method:"post" tags:"Task" summary:"拆分"`
	ProjectId int64 `json:"projectId" v:"required"`
	task.SplitInput
}

type SplitTaskRes struct {
	*task.Result
}

type MergeTasksReq struct {
	g.Meta    `path:"/api/v1/tasks/merge" method:"post" tags:"Task" summary:"合并"`
	ProjectId int64 `json:"projectId" v:"required"`
	task.MergeInput
}

type MergeTasksRes struct {
	*task.Result
}

type RetireTaskReq struct {
	g.Meta    `path:"/api/v1/tasks/retire" method:"post" tags:"Task" summary:"废止"`
	ProjectId int64 `json:"projectId" v:"required"`
	task.ReviewInput
}

type RetireTaskRes struct {
	*task.Result
}

type UndoLinkReq struct {
	g.Meta    `path:"/api/v1/tasks/undo" method:"post" tags:"Task" summary:"撤销合并或废止"`
	ProjectId int64 `json:"projectId" v:"required"`
	task.UndoInput
}

type UndoLinkRes struct {
	*task.Result
}

type CoverTaskReq struct {
	g.Meta    `path:"/api/v1/tasks/cover" method:"post" tags:"Task" summary:"顺带完成了另一个任务的一部分"`
	ProjectId int64 `json:"projectId" v:"required"`
	task.CoverInput
}

type CoverTaskRes struct {
	*task.Result
}

type PlanTasksReq struct {
	g.Meta    `path:"/api/v1/tasks/plan" method:"post" tags:"Task" summary:"设置分组、优先级和难度"`
	ProjectId int64 `json:"projectId" v:"required"`
	task.PlanInput
}

type PlanTasksRes struct {
	*task.PlanResult
}

type ShiftTasksReq struct {
	g.Meta    `path:"/api/v1/tasks/shift" method:"post" tags:"Task" summary:"暂停或恢复"`
	ProjectId int64 `json:"projectId" v:"required"`
	task.ShiftInput
}

type ShiftTasksRes struct {
	*task.PlanResult
}

type ListGroupsReq struct {
	g.Meta    `path:"/api/v1/groups/list" method:"post" tags:"Task" summary:"分组与进度"`
	ProjectId int64 `json:"projectId" v:"required"`
}

type ListGroupsRes struct {
	Items []task.GroupView `json:"items"`
}

type ListLocksReq struct {
	g.Meta    `path:"/api/v1/locks/list" method:"post" tags:"Task" summary:"谁在做、占用了什么"`
	ProjectId int64    `json:"projectId" v:"required"`
	Resources []string `json:"resources"`
}

type ListLocksRes struct {
	Items []task.LockView `json:"items"`
}

type ListEventsReq struct {
	g.Meta    `path:"/api/v1/events/list" method:"post" tags:"Task" summary:"活动记录"`
	ProjectId int64 `json:"projectId" v:"required"`
	Before    int64 `json:"before"`
	Limit     int   `json:"limit"`
}

type ListEventsRes struct {
	Items []task.EventView `json:"items"`
}

type ListInboxReq struct {
	g.Meta    `path:"/api/v1/inbox/list" method:"post" tags:"Task" summary:"我的未读通知"`
	ProjectId int64 `json:"projectId" v:"required"`
}

type ListInboxRes struct {
	Items []task.InboxItem `json:"items"`
}

type AckInboxReq struct {
	g.Meta    `path:"/api/v1/inbox/ack" method:"post" tags:"Task" summary:"标为已读"`
	ProjectId int64 `json:"projectId" v:"required"`
	Seq       int64 `json:"seq" v:"required"`
	UpTo      bool  `json:"upTo"`
}

type AckInboxRes struct {
	Count int `json:"count"`
}
