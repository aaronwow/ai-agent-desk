// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// Event is the golang structure for table event.
type Event struct {
	ProjectId  int64       `json:"projectId"  orm:"project_id"   ` //
	Seq        int64       `json:"seq"        orm:"seq"          ` //
	TaskId     int64       `json:"taskId"     orm:"task_id"      ` //
	Action     string      `json:"action"     orm:"action"       ` //
	Actor      string      `json:"actor"      orm:"actor"        ` //
	OnBehalfOf int64       `json:"onBehalfOf" orm:"on_behalf_of" ` //
	Batch      int         `json:"batch"      orm:"batch"        ` //
	Revision   int         `json:"revision"   orm:"revision"     ` //
	Detail     string      `json:"detail"     orm:"detail"       ` //
	Data       string      `json:"data"       orm:"data"         ` //
	CreatedAt  *gtime.Time `json:"createdAt"  orm:"created_at"   ` //
}
