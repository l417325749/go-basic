package xbootstrap

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/l417325749/go-basic/xconf"
	"github.com/l417325749/go-basic/xredis"
)

func TestStartupRollsBackInReverseOrder(t *testing.T) {
	redisErr := errors.New("redis startup")
	closeErr := errors.New("mysql cleanup")
	var closed []string
	open := func(name string, initErr, closeResult error) startupStep {
		return startupStep{name, func() (func() error, error) {
			return func() error {
				closed = append(closed, name)
				return closeResult
			}, initErr
		}}
	}
	r := &Runtime{}
	err := r.start(t.Context(), []startupStep{
		open("config", nil, nil), open("mysql", nil, closeErr), open("redis", redisErr, nil),
		{"hertz", func() (func() error, error) { t.Fatal("unexpected startup step"); return nil, nil }},
	})
	err = errors.Join(err, r.Close())
	if !errors.Is(err, redisErr) || !errors.Is(err, closeErr) {
		t.Fatalf("joined error = %v", err)
	}
	if err := r.Close(); !errors.Is(err, closeErr) {
		t.Fatalf("second Close = %v", err)
	}
	if !slices.Equal(closed, []string{"redis", "mysql", "config"}) {
		t.Fatalf("closed = %v", closed)
	}
}

func TestKitexFailureCanRetry(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.Mkdir("conf", 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = KitexClose() })
	write := func(body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join("conf", "conf.yaml"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("value: failed\nredis:\n  default:\n    addr: ''\n")
	if err := KitexInit(); err == nil {
		t.Fatal("expected Redis startup to fail")
	}
	if xconf.Get("value") != nil || xredis.HasInstance("default") {
		t.Fatal("failed runtime published defaults")
	}
	write("value: ready\n")
	if err := KitexInit(); err != nil {
		t.Fatal(err)
	}
	if xconf.Get("value") != "ready" {
		t.Fatal("runtime did not publish configuration")
	}
	if err := KitexClose(); err != nil {
		t.Fatal(err)
	}
	if xconf.Get("value") != nil {
		t.Fatal("closed runtime still published")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Start(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Start with canceled context = %v", err)
	}
}
