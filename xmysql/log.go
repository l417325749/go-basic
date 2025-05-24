package xmysql

import (
	"context"
	"time"

	"github.com/dromara/carbon/v2"
	"github.com/l417325749/go-basic/xlog"
	"github.com/l417325749/go-basic/xtrace"
	"gorm.io/gorm/logger"
)

type DbLog struct {
	LogLevel logger.LogLevel
}

func (l *DbLog) LogMode(level logger.LogLevel) logger.Interface {
	l.LogLevel = level
	return l
}

func (l *DbLog) Info(ctx context.Context, msg string, data ...interface{}) {
	if l.LogLevel > logger.Info {
		return
	}
	xlog.Info().Ctx(ctx).Any("sqlData", data).Str("sqlMsg", msg).Msg("sql")
}
func (l *DbLog) Warn(ctx context.Context, msg string, data ...interface{}) {
	if l.LogLevel > logger.Warn {
		return
	}
	xlog.Warn().Ctx(ctx).Any("sqlData", data).Str("sqlMsg", msg).Msg("sql")
}

func (l *DbLog) Error(ctx context.Context, msg string, data ...interface{}) {
	if l.LogLevel > logger.Error {
		return
	}
	xlog.Error().Ctx(ctx).Any("sqlData", data).Str("sqlMsg", msg).Msg("sql")
}

func (l *DbLog) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	sql, rows := fc()
	if err != nil {
		xlog.Error().Ctx(ctx).Err(err).Str(xtrace.RequestStartTime, carbon.CreateFromStdTime(begin).ToDateTimeMicroString()).Str("sql", sql).Int64("rows", rows).Float64(xtrace.SingleUseTime, xtrace.CostTime(begin)).Msg("sql")
	} else {
		xlog.Debug().Ctx(ctx).Str(xtrace.RequestStartTime, carbon.CreateFromStdTime(begin).ToDateTimeMicroString()).Str("sql", sql).Int64("rows", rows).Float64(xtrace.SingleUseTime, xtrace.CostTime(begin)).Msg("sql")
	}
}
