package xhttp

import (
	"context"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/l417325749/go-basic/xtrace"
)

// HertzTraceMiddleware 从 X-Trace-Id、X-Request-Id 提取链路 ID。已有 traceId 且请求头为空时保持不变。
func HertzTraceMiddleware() app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		traceID := string(c.GetHeader("X-Trace-Id"))
		if traceID == "" {
			traceID = string(c.GetHeader("X-Request-Id"))
		}
		if traceID != "" {
			ctx = xtrace.WithIncomingTrace(ctx, traceID)
		} else {
			ctx = xtrace.SetTrace(ctx)
		}
		c.Next(ctx)
	}
}
