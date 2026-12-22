// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// WorkNote is the golang structure for table work_note.
type WorkNote struct {
	Id        int64       `json:"id"        orm:"id"         ` //
	ProjectId int64       `json:"projectId" orm:"project_id" ` //
	TaskId    int64       `json:"taskId"    orm:"task_id"    ` //
	EventSeq  int64       `json:"eventSeq"  orm:"event_seq"  ` //
	Author    string      `json:"author"    orm:"author"     ` //
	Done      string      `json:"done"      orm:"done"       ` //
	Why       string      `json:"why"       orm:"why"        ` //
	Version   string      `json:"version"   orm:"version"    ` //
	Blocked   string      `json:"blocked"   orm:"blocked"    ` //
	NextStep  string      `json:"nextStep"  orm:"next_step"  ` //
	CreatedAt *gtime.Time `json:"createdAt" orm:"created_at" ` //
}
