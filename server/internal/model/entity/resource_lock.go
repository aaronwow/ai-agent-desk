// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// ResourceLock is the golang structure for table resource_lock.
type ResourceLock struct {
	Id         int64       `json:"id"         orm:"id"          ` //
	ProjectId  int64       `json:"projectId"  orm:"project_id"  ` //
	ClaimId    string      `json:"claimId"    orm:"claim_id"    ` //
	Kind       string      `json:"kind"       orm:"kind"        ` //
	ResKey     string      `json:"resKey"     orm:"res_key"     ` //
	IsShared   bool        `json:"isShared"   orm:"is_shared"   ` //
	ReleasedAt *gtime.Time `json:"releasedAt" orm:"released_at" ` //
	CreatedAt  *gtime.Time `json:"createdAt"  orm:"created_at"  ` //
}
