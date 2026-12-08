package xredis

import (
	"context"
	"errors"
	"testing"

	"github.com/redis/go-redis/v9"
)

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
