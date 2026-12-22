// Package v1 是 project、成员和 AI 身份的接口。
package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	"gandi.icu/agent-desk/internal/service/project"
)

type ListProjectsReq struct {
	g.Meta `path:"/api/v1/projects/list" method:"post" tags:"Project" summary:"我参与的 project"`
}

type ListProjectsRes struct {
	Items []project.View `json:"items"`
}

type CreateProjectReq struct {
	g.Meta `path:"/api/v1/projects/create" method:"post" tags:"Project" summary:"新建 project"`
	project.CreateInput
}

type CreateProjectRes struct {
	Id int64 `json:"id"`
}

type GetProjectReq struct {
	g.Meta    `path:"/api/v1/projects/get" method:"post" tags:"Project" summary:"project 设置与概况"`
	ProjectId int64 `json:"projectId" v:"required"`
}

type GetProjectRes struct {
	*project.View
}

type UpdateProjectReq struct {
	g.Meta    `path:"/api/v1/projects/update" method:"post" tags:"Project" summary:"修改 project 设置"`
	ProjectId int64 `json:"projectId" v:"required"`
	project.UpdateInput
}

type UpdateProjectRes struct {
}

type ListMembersReq struct {
	g.Meta    `path:"/api/v1/members/list" method:"post" tags:"Project" summary:"成员列表"`
	ProjectId int64 `json:"projectId" v:"required"`
}

type ListMembersRes struct {
	Items []project.Member `json:"items"`
}

type SetMemberReq struct {
	g.Meta    `path:"/api/v1/members/set" method:"post" tags:"Project" summary:"增加、改角色或移出成员"`
	ProjectId int64 `json:"projectId" v:"required"`
	project.SetMemberInput
}

type SetMemberRes struct {
}

type ListAgentsReq struct {
	g.Meta    `path:"/api/v1/agents/list" method:"post" tags:"Project" summary:"AI 列表"`
	ProjectId int64 `json:"projectId" v:"required"`
}

type ListAgentsRes struct {
	Items []project.Agent `json:"items"`
}

type CreateAgentReq struct {
	g.Meta    `path:"/api/v1/agents/create" method:"post" tags:"Project" summary:"连接新的 AI，令牌只返回一次"`
	ProjectId int64 `json:"projectId" v:"required"`
	project.CreateAgentInput
}

type CreateAgentRes struct {
	*project.Credential
}

type RotateTokenReq struct {
	g.Meta    `path:"/api/v1/agents/rotate" method:"post" tags:"Project" summary:"换发令牌"`
	ProjectId int64 `json:"projectId" v:"required"`
	AgentId   int64 `json:"agentId" v:"required"`
	Days      int   `json:"days"`
}

type RotateTokenRes struct {
	*project.Credential
}

type DisableAgentReq struct {
	g.Meta    `path:"/api/v1/agents/disable" method:"post" tags:"Project" summary:"停用 AI"`
	ProjectId int64 `json:"projectId" v:"required"`
	AgentId   int64 `json:"agentId" v:"required"`
}

type DisableAgentRes struct {
}
