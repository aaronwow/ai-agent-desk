// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// Event is the golang structure of table event for DAO operations like Where/Data.
type Event struct {
	g.Meta     `orm:"table:event, do:true"`
	ProjectId  any         //
	Seq        any         //
	TaskId     any         //
	Action     any         //
	Actor      any         //
	OnBehalfOf any         //
	Batch      any         //
	Revision   any         //
	Detail     any         //
	Data       any         //
	CreatedAt  *gtime.Time //
}
