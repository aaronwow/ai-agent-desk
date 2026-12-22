// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// Artifact is the golang structure for table artifact.
type Artifact struct {
	Id        int64       `json:"id"        orm:"id"         ` //
	ProjectId int64       `json:"projectId" orm:"project_id" ` //
	TaskId    int64       `json:"taskId"    orm:"task_id"    ` //
	NoteId    int64       `json:"noteId"    orm:"note_id"    ` //
	Kind      string      `json:"kind"      orm:"kind"       ` //
	Ref       string      `json:"ref"       orm:"ref"        ` //
	Purpose   string      `json:"purpose"   orm:"purpose"    ` //
	Digest    string      `json:"digest"    orm:"digest"     ` //
	CreatedAt *gtime.Time `json:"createdAt" orm:"created_at" ` //
}
