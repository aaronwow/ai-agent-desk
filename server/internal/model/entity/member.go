// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// Member is the golang structure for table member.
type Member struct {
	ProjectId int64       `json:"projectId" orm:"project_id" ` //
	UserId    int64       `json:"userId"    orm:"user_id"    ` //
	Role      string      `json:"role"      orm:"role"       ` //
	CreatedAt *gtime.Time `json:"createdAt" orm:"created_at" ` //
}
