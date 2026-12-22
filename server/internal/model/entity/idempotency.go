// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// Idempotency is the golang structure for table idempotency.
type Idempotency struct {
	ProjectId     int64       `json:"projectId"     orm:"project_id"     ` //
	Actor         string      `json:"actor"         orm:"actor"          ` //
	Key           string      `json:"key"           orm:"key"            ` //
	RequestDigest string      `json:"requestDigest" orm:"request_digest" ` //
	Response      string      `json:"response"      orm:"response"       ` //
	CreatedAt     *gtime.Time `json:"createdAt"     orm:"created_at"     ` //
}
