// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// Agent is the golang structure of table agent for DAO operations like Where/Data.
type Agent struct {
	g.Meta     `orm:"table:agent, do:true"`
	Id         any         //
	ProjectId  any         //
	UserId     any         //
	Name       any         //
	Scopes     any         //
	IsActive   any         //
	LastSeenAt *gtime.Time //
	CreatedAt  *gtime.Time //
}
