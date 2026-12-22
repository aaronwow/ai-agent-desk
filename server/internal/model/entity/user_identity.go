// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// UserIdentity is the golang structure for table user_identity.
type UserIdentity struct {
	Provider  string      `json:"provider"  orm:"provider"   ` //
	Subject   string      `json:"subject"   orm:"subject"    ` //
	UserId    int64       `json:"userId"    orm:"user_id"    ` //
	CreatedAt *gtime.Time `json:"createdAt" orm:"created_at" ` //
}
