// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// UserSession is the golang structure for table user_session.
type UserSession struct {
	TokenDigest string      `json:"tokenDigest" orm:"token_digest" ` //
	UserId      int64       `json:"userId"      orm:"user_id"      ` //
	ExpiresAt   *gtime.Time `json:"expiresAt"   orm:"expires_at"   ` //
	CreatedAt   *gtime.Time `json:"createdAt"   orm:"created_at"   ` //
}
