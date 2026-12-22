// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// WorkNote is the golang structure of table work_note for DAO operations like Where/Data.
type WorkNote struct {
	g.Meta    `orm:"table:work_note, do:true"`
	Id        any         //
	ProjectId any         //
	TaskId    any         //
	EventSeq  any         //
	Author    any         //
	Done      any         //
	Why       any         //
	Version   any         //
	Blocked   any         //
	NextStep  any         //
	CreatedAt *gtime.Time //
}
