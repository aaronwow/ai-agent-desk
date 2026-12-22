// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// Agent is the golang structure for table agent.
type Agent struct {
	Id         int64       `json:"id"         orm:"id"           ` //
	ProjectId  int64       `json:"projectId"  orm:"project_id"   ` //
	UserId     int64       `json:"userId"     orm:"user_id"      ` //
	Name       string      `json:"name"       orm:"name"         ` //
	Scopes     string      `json:"scopes"     orm:"scopes"       ` //
	IsActive   bool        `json:"isActive"   orm:"is_active"    ` //
	LastSeenAt *gtime.Time `json:"lastSeenAt" orm:"last_seen_at" ` //
	CreatedAt  *gtime.Time `json:"createdAt"  orm:"created_at"   ` //
}
