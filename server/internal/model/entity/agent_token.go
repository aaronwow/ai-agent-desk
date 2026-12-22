// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// AgentToken is the golang structure for table agent_token.
type AgentToken struct {
	Id          int64       `json:"id"          orm:"id"           ` //
	AgentId     int64       `json:"agentId"     orm:"agent_id"     ` //
	TokenDigest string      `json:"tokenDigest" orm:"token_digest" ` //
	Hint        string      `json:"hint"        orm:"hint"         ` //
	ExpiresAt   *gtime.Time `json:"expiresAt"   orm:"expires_at"   ` //
	RevokedAt   *gtime.Time `json:"revokedAt"   orm:"revoked_at"   ` //
	CreatedAt   *gtime.Time `json:"createdAt"   orm:"created_at"   ` //
}
