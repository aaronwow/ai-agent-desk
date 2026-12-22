// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// ResourceLock is the golang structure of table resource_lock for DAO operations like Where/Data.
type ResourceLock struct {
	g.Meta     `orm:"table:resource_lock, do:true"`
	Id         any         //
	ProjectId  any         //
	ClaimId    any         //
	Kind       any         //
	ResKey     any         //
	IsShared   any         //
	ReleasedAt *gtime.Time //
	CreatedAt  *gtime.Time //
}
