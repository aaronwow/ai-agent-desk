package task

import (
	"context"

	"gandi.icu/agent-desk/api/task/v1"
	"gandi.icu/agent-desk/internal/service/task"
)

func (c *ControllerV1) ListTasks(ctx context.Context, req *v1.ListTasksReq) (res *v1.ListTasksRes, err error) {
	output, err := c.service.ListTasks(ctx, req.ProjectId, task.ListInput{
		Lane: req.Lane, Status: req.Status, Group: req.Group, Level: req.Level, Search: req.Search,
		Mine: req.Mine, Closed: req.Closed, Page: req.Page, PageSize: req.PageSize,
	})
	return &v1.ListTasksRes{ListOutput: output}, err
}

func (c *ControllerV1) GetTask(ctx context.Context, req *v1.GetTaskReq) (res *v1.GetTaskRes, err error) {
	detail, err := c.service.GetTask(ctx, req.ProjectId, req.Key)
	return &v1.GetTaskRes{Detail: detail}, err
}

func (c *ControllerV1) FindRelated(ctx context.Context, req *v1.FindRelatedReq) (res *v1.FindRelatedRes, err error) {
	items, err := c.service.FindRelated(ctx, req.ProjectId, req.Key)
	return &v1.FindRelatedRes{Items: items}, err
}

func (c *ControllerV1) CreateTask(ctx context.Context, req *v1.CreateTaskReq) (res *v1.CreateTaskRes, err error) {
	result, err := c.service.CreateTask(ctx, req.ProjectId, task.CreateTaskInput{NewTask: req.NewTask, RequestID: requestID(ctx)})
	return &v1.CreateTaskRes{Result: result}, err
}

func (c *ControllerV1) EditTask(ctx context.Context, req *v1.EditTaskReq) (res *v1.EditTaskRes, err error) {
	req.EditTaskInput.RequestID = requestID(ctx)
	result, err := c.service.EditTask(ctx, req.ProjectId, req.EditTaskInput)
	return &v1.EditTaskRes{Result: result}, err
}

func (c *ControllerV1) ClaimTask(ctx context.Context, req *v1.ClaimTaskReq) (res *v1.ClaimTaskRes, err error) {
	req.ClaimInput.RequestID = requestID(ctx)
	result, err := c.service.ClaimTask(ctx, req.ProjectId, req.ClaimInput)
	return &v1.ClaimTaskRes{Result: result}, err
}

func (c *ControllerV1) ClaimGroup(ctx context.Context, req *v1.ClaimGroupReq) (res *v1.ClaimGroupRes, err error) {
	req.ClaimGroupInput.RequestID = requestID(ctx)
	result, err := c.service.ClaimGroup(ctx, req.ProjectId, req.ClaimGroupInput)
	return &v1.ClaimGroupRes{Result: result}, err
}

func (c *ControllerV1) OfferTask(ctx context.Context, req *v1.OfferTaskReq) (res *v1.OfferTaskRes, err error) {
	req.OfferInput.RequestID = requestID(ctx)
	result, err := c.service.OfferTask(ctx, req.ProjectId, req.OfferInput)
	return &v1.OfferTaskRes{Result: result}, err
}

func (c *ControllerV1) CancelOffer(ctx context.Context, req *v1.CancelOfferReq) (res *v1.CancelOfferRes, err error) {
	req.CancelOfferInput.RequestID = requestID(ctx)
	result, err := c.service.CancelOffer(ctx, req.ProjectId, req.CancelOfferInput)
	return &v1.CancelOfferRes{Result: result}, err
}

func (c *ControllerV1) CheckpointTask(ctx context.Context, req *v1.CheckpointTaskReq) (res *v1.CheckpointTaskRes, err error) {
	req.NoteInput.RequestID = requestID(ctx)
	result, err := c.service.CheckpointTask(ctx, req.ProjectId, req.NoteInput)
	return &v1.CheckpointTaskRes{Result: result}, err
}

func (c *ControllerV1) HandoffTask(ctx context.Context, req *v1.HandoffTaskReq) (res *v1.HandoffTaskRes, err error) {
	req.NoteInput.RequestID = requestID(ctx)
	result, err := c.service.HandoffTask(ctx, req.ProjectId, req.NoteInput)
	return &v1.HandoffTaskRes{Result: result}, err
}

func (c *ControllerV1) BlockTask(ctx context.Context, req *v1.BlockTaskReq) (res *v1.BlockTaskRes, err error) {
	req.NoteInput.RequestID = requestID(ctx)
	result, err := c.service.BlockTask(ctx, req.ProjectId, req.NoteInput)
	return &v1.BlockTaskRes{Result: result}, err
}

func (c *ControllerV1) FinishTask(ctx context.Context, req *v1.FinishTaskReq) (res *v1.FinishTaskRes, err error) {
	req.NoteInput.RequestID = requestID(ctx)
	result, err := c.service.FinishTask(ctx, req.ProjectId, req.NoteInput)
	return &v1.FinishTaskRes{Result: result}, err
}

func (c *ControllerV1) AcceptTask(ctx context.Context, req *v1.AcceptTaskReq) (res *v1.AcceptTaskRes, err error) {
	req.ReviewInput.RequestID = requestID(ctx)
	result, err := c.service.AcceptTask(ctx, req.ProjectId, req.ReviewInput)
	return &v1.AcceptTaskRes{Result: result}, err
}

func (c *ControllerV1) ReturnTask(ctx context.Context, req *v1.ReturnTaskReq) (res *v1.ReturnTaskRes, err error) {
	req.ReviewInput.RequestID = requestID(ctx)
	result, err := c.service.ReturnTask(ctx, req.ProjectId, req.ReviewInput)
	return &v1.ReturnTaskRes{Result: result}, err
}

func (c *ControllerV1) ReopenTask(ctx context.Context, req *v1.ReopenTaskReq) (res *v1.ReopenTaskRes, err error) {
	req.ReviewInput.RequestID = requestID(ctx)
	result, err := c.service.ReopenTask(ctx, req.ProjectId, req.ReviewInput)
	return &v1.ReopenTaskRes{Result: result}, err
}

func (c *ControllerV1) AdjustLocks(ctx context.Context, req *v1.AdjustLocksReq) (res *v1.AdjustLocksRes, err error) {
	req.AdjustLocksInput.RequestID = requestID(ctx)
	result, err := c.service.AdjustLocks(ctx, req.ProjectId, req.AdjustLocksInput)
	return &v1.AdjustLocksRes{Result: result}, err
}

func (c *ControllerV1) ForceRelease(ctx context.Context, req *v1.ForceReleaseReq) (res *v1.ForceReleaseRes, err error) {
	req.ForceReleaseInput.RequestID = requestID(ctx)
	result, err := c.service.ForceRelease(ctx, req.ProjectId, req.ForceReleaseInput)
	return &v1.ForceReleaseRes{Result: result}, err
}

func (c *ControllerV1) LinkTasks(ctx context.Context, req *v1.LinkTasksReq) (res *v1.LinkTasksRes, err error) {
	req.LinkInput.RequestID = requestID(ctx)
	result, err := c.service.LinkTasks(ctx, req.ProjectId, req.LinkInput)
	return &v1.LinkTasksRes{Result: result}, err
}

func (c *ControllerV1) SplitTask(ctx context.Context, req *v1.SplitTaskReq) (res *v1.SplitTaskRes, err error) {
	req.SplitInput.RequestID = requestID(ctx)
	result, err := c.service.SplitTask(ctx, req.ProjectId, req.SplitInput)
	return &v1.SplitTaskRes{Result: result}, err
}

func (c *ControllerV1) MergeTasks(ctx context.Context, req *v1.MergeTasksReq) (res *v1.MergeTasksRes, err error) {
	req.MergeInput.RequestID = requestID(ctx)
	result, err := c.service.MergeTasks(ctx, req.ProjectId, req.MergeInput)
	return &v1.MergeTasksRes{Result: result}, err
}

func (c *ControllerV1) RetireTask(ctx context.Context, req *v1.RetireTaskReq) (res *v1.RetireTaskRes, err error) {
	req.ReviewInput.RequestID = requestID(ctx)
	result, err := c.service.RetireTask(ctx, req.ProjectId, req.ReviewInput)
	return &v1.RetireTaskRes{Result: result}, err
}

func (c *ControllerV1) UndoLink(ctx context.Context, req *v1.UndoLinkReq) (res *v1.UndoLinkRes, err error) {
	req.UndoInput.RequestID = requestID(ctx)
	result, err := c.service.UndoLink(ctx, req.ProjectId, req.UndoInput)
	return &v1.UndoLinkRes{Result: result}, err
}

func (c *ControllerV1) CoverTask(ctx context.Context, req *v1.CoverTaskReq) (res *v1.CoverTaskRes, err error) {
	req.CoverInput.RequestID = requestID(ctx)
	result, err := c.service.CoverTask(ctx, req.ProjectId, req.CoverInput)
	return &v1.CoverTaskRes{Result: result}, err
}

func (c *ControllerV1) PlanTasks(ctx context.Context, req *v1.PlanTasksReq) (res *v1.PlanTasksRes, err error) {
	req.PlanInput.RequestID = requestID(ctx)
	result, err := c.service.PlanTasks(ctx, req.ProjectId, req.PlanInput)
	return &v1.PlanTasksRes{PlanResult: result}, err
}

func (c *ControllerV1) ShiftTasks(ctx context.Context, req *v1.ShiftTasksReq) (res *v1.ShiftTasksRes, err error) {
	req.ShiftInput.RequestID = requestID(ctx)
	result, err := c.service.ShiftTasks(ctx, req.ProjectId, req.ShiftInput)
	return &v1.ShiftTasksRes{PlanResult: result}, err
}

func (c *ControllerV1) ListGroups(ctx context.Context, req *v1.ListGroupsReq) (res *v1.ListGroupsRes, err error) {
	items, err := c.service.ListGroups(ctx, req.ProjectId)
	return &v1.ListGroupsRes{Items: items}, err
}

func (c *ControllerV1) ListLocks(ctx context.Context, req *v1.ListLocksReq) (res *v1.ListLocksRes, err error) {
	items, err := c.service.ListLocks(ctx, req.ProjectId, req.Resources)
	return &v1.ListLocksRes{Items: items}, err
}

func (c *ControllerV1) ListEvents(ctx context.Context, req *v1.ListEventsReq) (res *v1.ListEventsRes, err error) {
	items, err := c.service.ListEvents(ctx, req.ProjectId, req.Before, req.Limit)
	return &v1.ListEventsRes{Items: items}, err
}

func (c *ControllerV1) ListInbox(ctx context.Context, req *v1.ListInboxReq) (res *v1.ListInboxRes, err error) {
	items, err := c.service.ListInbox(ctx, req.ProjectId)
	return &v1.ListInboxRes{Items: items}, err
}

func (c *ControllerV1) AckInbox(ctx context.Context, req *v1.AckInboxReq) (res *v1.AckInboxRes, err error) {
	count, err := c.service.AckInbox(ctx, req.ProjectId, req.Seq, req.UpTo)
	return &v1.AckInboxRes{Count: count}, err
}
