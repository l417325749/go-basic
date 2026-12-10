package xmysql

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/dromara/carbon/v2"
	"github.com/l417325749/go-basic/xlog"
	"github.com/l417325749/go-basic/xtrace"
	"gorm.io/gorm/logger"
)

type DbLog struct {
	LogLevel      logger.LogLevel
	SlowThreshold time.Duration
}

// ParamsFilter keeps GORM from interpolating bound values into logged SQL.
func (*DbLog) ParamsFilter(_ context.Context, query string, _ ...interface{}) (string, []interface{}) {
	return query, nil
}

func (l *DbLog) LogMode(level logger.LogLevel) logger.Interface {
	copied := *l
	copied.LogLevel = level
	return &copied
}

func (l *DbLog) Info(ctx context.Context, msg string, _ ...interface{}) {
	if l.LogLevel < logger.Info {
		return
	}
	xlog.Info().Ctx(ctx).Str("sqlMsg", msg).Msg("sql")
}

func (l *DbLog) Warn(ctx context.Context, msg string, _ ...interface{}) {
	if l.LogLevel < logger.Warn {
		return
	}
	xlog.Warn().Ctx(ctx).Str("sqlMsg", msg).Msg("sql")
}

func (l *DbLog) Error(ctx context.Context, msg string, _ ...interface{}) {
	if l.LogLevel < logger.Error {
		return
	}
	xlog.Error().Ctx(ctx).Str("sqlMsg", msg).Msg("sql")
}

func (l *DbLog) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	kind := classifySQL(l.LogLevel, err, time.Since(begin), l.SlowThreshold)
	if kind == sqlSkip {
		return
	}
	sql, rows := fc()
	event := xlog.Debug()
	msg := "sql"
	switch kind {
	case sqlError:
		event = xlog.Error().Str("error_type", fmt.Sprintf("%T", err))
		msg = "sql_error"
	case sqlNotFound:
		msg = "sql_not_found"
	case sqlSlow:
		event = xlog.Warn()
		msg = "sql_slow"
	}
	event.Ctx(ctx).
		Str(xtrace.RequestStartTime, carbon.CreateFromStdTime(begin).ToDateTimeMicroString()).
		Str("sql", sql).
		Int64("rows", rows).
		Float64(xtrace.SingleUseTime, xtrace.CostTime(begin)).
		Msg(msg)
}

type sqlLogKind int

const (
	sqlSkip sqlLogKind = iota
	sqlDebug
	sqlNotFound
	sqlSlow
	sqlError
)

func classifySQL(level logger.LogLevel, err error, elapsed, slow time.Duration) sqlLogKind {
	if level <= logger.Silent {
		return sqlSkip
	}
	switch {
	case err != nil && !errors.Is(err, logger.ErrRecordNotFound):
		if level < logger.Error {
			return sqlSkip
		}
		return sqlError
	case err != nil:
		if level < logger.Info {
			return sqlSkip
		}
		return sqlNotFound
	case slow > 0 && elapsed >= slow:
		if level < logger.Warn {
			return sqlSkip
		}
		return sqlSlow
	default:
		if level < logger.Info {
			return sqlSkip
		}
		return sqlDebug
	}
}
