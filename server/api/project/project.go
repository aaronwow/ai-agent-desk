// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package project

import (
	"context"

	"gandi.icu/agent-desk/api/project/v1"
)

type IProjectV1 interface {
	ListProjects(ctx context.Context, req *v1.ListProjectsReq) (res *v1.ListProjectsRes, err error)
	CreateProject(ctx context.Context, req *v1.CreateProjectReq) (res *v1.CreateProjectRes, err error)
	GetProject(ctx context.Context, req *v1.GetProjectReq) (res *v1.GetProjectRes, err error)
	UpdateProject(ctx context.Context, req *v1.UpdateProjectReq) (res *v1.UpdateProjectRes, err error)
	ListMembers(ctx context.Context, req *v1.ListMembersReq) (res *v1.ListMembersRes, err error)
	SetMember(ctx context.Context, req *v1.SetMemberReq) (res *v1.SetMemberRes, err error)
	ListAgents(ctx context.Context, req *v1.ListAgentsReq) (res *v1.ListAgentsRes, err error)
	CreateAgent(ctx context.Context, req *v1.CreateAgentReq) (res *v1.CreateAgentRes, err error)
	RotateToken(ctx context.Context, req *v1.RotateTokenReq) (res *v1.RotateTokenRes, err error)
	DisableAgent(ctx context.Context, req *v1.DisableAgentReq) (res *v1.DisableAgentRes, err error)
}
