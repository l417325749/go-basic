package xredis

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/l417325749/go-basic/internal/defaults"
	"github.com/l417325749/go-basic/xlog"
	"github.com/redis/go-redis/v9"
	"github.com/rs/zerolog"
)

func TestCommandLogOmitsArgumentsByDefault(t *testing.T) {
	var logs bytes.Buffer
	defaults.Publish(&defaults.Resources{"logger": &xlog.Output{Logger: zerolog.New(&logs)}})
	t.Cleanup(func() { defaults.Publish(nil) })
	cmd := redis.NewStatusCmd(t.Context(), "auth", "private-password")
	for _, logArgs := range []bool{false, true} {
		for _, err := range []error{nil, errors.New("private-error")} {
			logs.Reset()
			hook := (HookLog{LogArgs: logArgs}).ProcessHook(func(context.Context, redis.Cmder) error { return err })
			if got := hook(t.Context(), cmd); got != err {
				t.Fatalf("hook error = %v, want %v", got, err)
			}
			log := logs.String()
			if strings.Contains(log, "private-") || !strings.Contains(log, `"cmd":"auth"`) ||
				strings.Contains(log, "cmdArgs") != logArgs || strings.Contains(log, "***") != logArgs {
				t.Fatalf("log_args=%v, log=%s", logArgs, log)
			}
		}
	}
}

func TestProcessHookReturnsNextError(t *testing.T) {
	want := errors.New("boom")
	hook := HookLog{}.ProcessHook(func(context.Context, redis.Cmder) error {
		return want
	})
	cmd := redis.NewStringCmd(context.Background(), "get", "k")
	if err := hook(context.Background(), cmd); !errors.Is(err, want) {
		t.Fatalf("got %v", err)
	}
}

func TestPipelineHookReturnsNextError(t *testing.T) {
	want := errors.New("pipeline")
	hook := HookLog{}.ProcessPipelineHook(func(context.Context, []redis.Cmder) error {
		return want
	})
	if err := hook(context.Background(), nil); !errors.Is(err, want) {
		t.Fatalf("got %v", err)
	}
}

func TestSanitizeArgsHidesAuth(t *testing.T) {
	out := sanitizeArgs([]interface{}{"AUTH", "secret-password"})
	if out[1] != "***" {
		t.Fatalf("password leaked: %#v", out)
	}
}
