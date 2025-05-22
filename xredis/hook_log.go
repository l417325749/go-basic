package xredis

import (
	"context"
	"github.com/dromara/carbon/v2"
	"github.com/redis/go-redis/v9"
	"hertz/xlog"
	"hertz/xtrace"
	"net"
	"time"
)

type HookLog struct{}

func (HookLog) DialHook(next redis.DialHook) redis.DialHook {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		return next(ctx, network, addr)
	}
}

func (HookLog) ProcessHook(next redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) error {
		startTime := time.Now()
		next(ctx, cmd)
		xlog.Info().
			Ctx(ctx).
			Str(xtrace.RequestStartTime, carbon.CreateFromStdTime(startTime).ToDateTimeMicroString()).
			Float64(xtrace.SingleUseTime, xtrace.CostTime(startTime)).
			Any("cmdArgs", cmd.Args()).
			Msg("redisCmd")
		return nil
	}
}

func (HookLog) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return func(ctx context.Context, cmds []redis.Cmder) error {
		return next(ctx, cmds)
	}
}
