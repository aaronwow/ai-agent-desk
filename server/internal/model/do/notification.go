// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// Notification is the golang structure of table notification for DAO operations like Where/Data.
type Notification struct {
	g.Meta    `orm:"table:notification, do:true"`
	ProjectId any         //
	EventSeq  any         //
	Recipient any         //
	Message   any         //
	ReadAt    *gtime.Time //
	CreatedAt *gtime.Time //
}
