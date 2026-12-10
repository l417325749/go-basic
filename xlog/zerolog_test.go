package xlog

import (
	"bytes"
	"strings"
	"testing"

	"github.com/l417325749/go-basic/xtrace"
	"github.com/rs/zerolog"
)

func TestInfoUsesCurrentLogger(t *testing.T) {
	var buf bytes.Buffer
	t.Cleanup(func() { local.Store(nil) })
	local.Store(&Output{Logger: zerolog.New(&buf).Level(zerolog.InfoLevel)})
	Info().Msg("hello-from-current")
	if !strings.Contains(buf.String(), "hello-from-current") {
		t.Fatalf("日志被丢掉了: %q", buf.String())
	}
}

func TestTraceHookReadsContext(t *testing.T) {
	var buf bytes.Buffer
	t.Cleanup(func() { local.Store(nil) })
	local.Store(&Output{Logger: zerolog.New(&buf).Level(zerolog.InfoLevel).Hook(traceHook{})})
	ctx := xtrace.WithIncomingTrace(nil, "trace-from-ctx")
	Info().Ctx(ctx).Msg("with-trace")
	if !strings.Contains(buf.String(), "trace-from-ctx") {
		t.Fatalf("traceId 没有写入日志: %q", buf.String())
	}
}
