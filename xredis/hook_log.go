package xredis

import (
	"context"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/dromara/carbon/v2"
	"github.com/l417325749/go-basic/xlog"
	"github.com/l417325749/go-basic/xtrace"
	"github.com/redis/go-redis/v9"
)

type HookLog struct{ LogArgs bool }

func (HookLog) DialHook(next redis.DialHook) redis.DialHook {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		return next(ctx, network, addr)
	}
}

func (h HookLog) ProcessHook(next redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) error {
		startTime := time.Now()
		err := next(ctx, cmd)
		var args any
		if h.LogArgs {
			args = sanitizeArgs(cmd.Args())
		}
		logCmd(ctx, startTime, err, cmd.Name(), args)
		return err
	}
}

func (HookLog) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return func(ctx context.Context, cmds []redis.Cmder) error {
		startTime := time.Now()
		err := next(ctx, cmds)
		names := make([]string, len(cmds))
		for i, cmd := range cmds {
			names[i] = cmd.Name()
		}
		logCmd(ctx, startTime, err, "pipeline", names)
		return err
	}
}

func logCmd(ctx context.Context, start time.Time, err error, name string, args any) {
	event := xlog.Debug()
	if err != nil {
		event = xlog.Error().Str("error_type", fmt.Sprintf("%T", err))
	}
	if args != nil {
		event.Any("cmdArgs", args)
	}
	event.Ctx(ctx).
		Str(xtrace.RequestStartTime, carbon.CreateFromStdTime(start).ToDateTimeMicroString()).
		Float64(xtrace.SingleUseTime, xtrace.CostTime(start)).
		Str("cmd", name).
		Msg("redisCmd")
}

func sanitizeArgs(args []interface{}) []interface{} {
	if len(args) == 0 {
		return args
	}
	out := make([]interface{}, len(args))
	copy(out, args)
	name := strings.ToLower(fmt.Sprint(args[0]))
	if name == "auth" || name == "hello" {
		for i := 1; i < len(out); i++ {
			out[i] = "***"
		}
		return out
	}
	for i, arg := range out {
		switch v := arg.(type) {
		case string:
			if len(v) > 256 {
				out[i] = v[:256] + "...(truncated)"
			}
		case []byte:
			if len(v) > 256 {
				out[i] = string(v[:256]) + "...(truncated)"
			}
		}
	}
	return out
}
