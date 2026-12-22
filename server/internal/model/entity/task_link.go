// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// TaskLink is the golang structure for table task_link.
type TaskLink struct {
	ProjectId int64       `json:"projectId" orm:"project_id" ` //
	TaskId    int64       `json:"taskId"    orm:"task_id"    ` //
	TargetId  int64       `json:"targetId"  orm:"target_id"  ` //
	Kind      string      `json:"kind"      orm:"kind"       ` //
	CreatedAt *gtime.Time `json:"createdAt" orm:"created_at" ` //
}
