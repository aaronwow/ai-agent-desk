// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// Task is the golang structure of table task for DAO operations like Where/Data.
type Task struct {
	g.Meta         `orm:"table:task, do:true"`
	Id             any         //
	ProjectId      any         //
	Key            any         //
	Type           any         //
	Title          any         //
	Goal           any         //
	Acceptance     any         //
	NextStep       any         //
	Status         any         //
	Stage          any         //
	Holder         any         //
	Batch          any         //
	Tier           any         //
	GroupKey       any         //
	Position       any         //
	PriorityReason any         //
	Level          any         //
	LevelNote      any         //
	DueOn          *gtime.Time //
	Fields         any         //
	Revision       any         //
	CreatedBy      any         //
	CreatedAt      *gtime.Time //
	UpdatedAt      *gtime.Time //
}
