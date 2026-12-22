// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// Notification is the golang structure for table notification.
type Notification struct {
	ProjectId int64       `json:"projectId" orm:"project_id" ` //
	EventSeq  int64       `json:"eventSeq"  orm:"event_seq"  ` //
	Recipient string      `json:"recipient" orm:"recipient"  ` //
	Message   string      `json:"message"   orm:"message"    ` //
	ReadAt    *gtime.Time `json:"readAt"    orm:"read_at"    ` //
	CreatedAt *gtime.Time `json:"createdAt" orm:"created_at" ` //
}
