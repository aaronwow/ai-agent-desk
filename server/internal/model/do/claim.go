// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// Claim is the golang structure of table claim for DAO operations like Where/Data.
type Claim struct {
	g.Meta     `orm:"table:claim, do:true"`
	Id         any         //
	ProjectId  any         //
	TaskId     any         //
	Batch      any         //
	Holder     any         //
	OfferedBy  any         //
	StartedAt  *gtime.Time //
	LeaseUntil *gtime.Time //
	RemindedAt *gtime.Time //
	EndedAt    *gtime.Time //
	EndReason  any         //
	CreatedAt  *gtime.Time //
}
