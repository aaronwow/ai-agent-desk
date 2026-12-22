// Package task 把 HTTP 请求转给任务 service，不含规则。
package task

import (
	"context"

	"github.com/gogf/gf/v2/frame/g"
)

// requestID 读取幂等键，网络重试时带同一个值就不会重复执行。
func requestID(ctx context.Context) string {
	return g.RequestFromCtx(ctx).Header.Get("Idempotency-Key")
}
