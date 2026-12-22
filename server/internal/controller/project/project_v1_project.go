package project

import (
	"context"

	"gandi.icu/agent-desk/api/project/v1"
)

func (c *ControllerV1) ListProjects(ctx context.Context, req *v1.ListProjectsReq) (res *v1.ListProjectsRes, err error) {
	items, err := c.service.ListProjects(ctx)
	return &v1.ListProjectsRes{Items: items}, err
}

func (c *ControllerV1) CreateProject(ctx context.Context, req *v1.CreateProjectReq) (res *v1.CreateProjectRes, err error) {
	id, err := c.service.CreateProject(ctx, req.CreateInput)
	return &v1.CreateProjectRes{Id: id}, err
}

func (c *ControllerV1) GetProject(ctx context.Context, req *v1.GetProjectReq) (res *v1.GetProjectRes, err error) {
	view, err := c.service.GetProject(ctx, req.ProjectId)
	return &v1.GetProjectRes{View: view}, err
}

func (c *ControllerV1) UpdateProject(ctx context.Context, req *v1.UpdateProjectReq) (res *v1.UpdateProjectRes, err error) {
	return &v1.UpdateProjectRes{}, c.service.UpdateProject(ctx, req.ProjectId, req.UpdateInput)
}

func (c *ControllerV1) ListMembers(ctx context.Context, req *v1.ListMembersReq) (res *v1.ListMembersRes, err error) {
	items, err := c.service.ListMembers(ctx, req.ProjectId)
	return &v1.ListMembersRes{Items: items}, err
}

func (c *ControllerV1) SetMember(ctx context.Context, req *v1.SetMemberReq) (res *v1.SetMemberRes, err error) {
	return &v1.SetMemberRes{}, c.service.SetMember(ctx, req.ProjectId, req.SetMemberInput)
}

func (c *ControllerV1) ListAgents(ctx context.Context, req *v1.ListAgentsReq) (res *v1.ListAgentsRes, err error) {
	items, err := c.service.ListAgents(ctx, req.ProjectId)
	return &v1.ListAgentsRes{Items: items}, err
}

func (c *ControllerV1) CreateAgent(ctx context.Context, req *v1.CreateAgentReq) (res *v1.CreateAgentRes, err error) {
	credential, err := c.service.CreateAgent(ctx, req.ProjectId, req.CreateAgentInput)
	return &v1.CreateAgentRes{Credential: credential}, err
}

func (c *ControllerV1) RotateToken(ctx context.Context, req *v1.RotateTokenReq) (res *v1.RotateTokenRes, err error) {
	credential, err := c.service.RotateToken(ctx, req.ProjectId, req.AgentId, req.Days)
	return &v1.RotateTokenRes{Credential: credential}, err
}

func (c *ControllerV1) DisableAgent(ctx context.Context, req *v1.DisableAgentReq) (res *v1.DisableAgentRes, err error) {
	return &v1.DisableAgentRes{}, c.service.DisableAgent(ctx, req.ProjectId, req.AgentId)
}
