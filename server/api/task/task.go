// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package task

import (
	"context"

	"gandi.icu/agent-desk/api/task/v1"
)

type ITaskV1 interface {
	ListTasks(ctx context.Context, req *v1.ListTasksReq) (res *v1.ListTasksRes, err error)
	GetTask(ctx context.Context, req *v1.GetTaskReq) (res *v1.GetTaskRes, err error)
	FindRelated(ctx context.Context, req *v1.FindRelatedReq) (res *v1.FindRelatedRes, err error)
	CreateTask(ctx context.Context, req *v1.CreateTaskReq) (res *v1.CreateTaskRes, err error)
	EditTask(ctx context.Context, req *v1.EditTaskReq) (res *v1.EditTaskRes, err error)
	ClaimTask(ctx context.Context, req *v1.ClaimTaskReq) (res *v1.ClaimTaskRes, err error)
	ClaimGroup(ctx context.Context, req *v1.ClaimGroupReq) (res *v1.ClaimGroupRes, err error)
	OfferTask(ctx context.Context, req *v1.OfferTaskReq) (res *v1.OfferTaskRes, err error)
	CancelOffer(ctx context.Context, req *v1.CancelOfferReq) (res *v1.CancelOfferRes, err error)
	CheckpointTask(ctx context.Context, req *v1.CheckpointTaskReq) (res *v1.CheckpointTaskRes, err error)
	HandoffTask(ctx context.Context, req *v1.HandoffTaskReq) (res *v1.HandoffTaskRes, err error)
	BlockTask(ctx context.Context, req *v1.BlockTaskReq) (res *v1.BlockTaskRes, err error)
	FinishTask(ctx context.Context, req *v1.FinishTaskReq) (res *v1.FinishTaskRes, err error)
	AcceptTask(ctx context.Context, req *v1.AcceptTaskReq) (res *v1.AcceptTaskRes, err error)
	ReturnTask(ctx context.Context, req *v1.ReturnTaskReq) (res *v1.ReturnTaskRes, err error)
	ReopenTask(ctx context.Context, req *v1.ReopenTaskReq) (res *v1.ReopenTaskRes, err error)
	AdjustLocks(ctx context.Context, req *v1.AdjustLocksReq) (res *v1.AdjustLocksRes, err error)
	ForceRelease(ctx context.Context, req *v1.ForceReleaseReq) (res *v1.ForceReleaseRes, err error)
	LinkTasks(ctx context.Context, req *v1.LinkTasksReq) (res *v1.LinkTasksRes, err error)
	SplitTask(ctx context.Context, req *v1.SplitTaskReq) (res *v1.SplitTaskRes, err error)
	MergeTasks(ctx context.Context, req *v1.MergeTasksReq) (res *v1.MergeTasksRes, err error)
	RetireTask(ctx context.Context, req *v1.RetireTaskReq) (res *v1.RetireTaskRes, err error)
	UndoLink(ctx context.Context, req *v1.UndoLinkReq) (res *v1.UndoLinkRes, err error)
	CoverTask(ctx context.Context, req *v1.CoverTaskReq) (res *v1.CoverTaskRes, err error)
	PlanTasks(ctx context.Context, req *v1.PlanTasksReq) (res *v1.PlanTasksRes, err error)
	ShiftTasks(ctx context.Context, req *v1.ShiftTasksReq) (res *v1.ShiftTasksRes, err error)
	ListGroups(ctx context.Context, req *v1.ListGroupsReq) (res *v1.ListGroupsRes, err error)
	ListLocks(ctx context.Context, req *v1.ListLocksReq) (res *v1.ListLocksRes, err error)
	ListEvents(ctx context.Context, req *v1.ListEventsReq) (res *v1.ListEventsRes, err error)
	ListInbox(ctx context.Context, req *v1.ListInboxReq) (res *v1.ListInboxRes, err error)
	AckInbox(ctx context.Context, req *v1.AckInboxReq) (res *v1.AckInboxRes, err error)
}
