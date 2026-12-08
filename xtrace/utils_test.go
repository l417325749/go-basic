package xtrace

import (
	"context"
	"testing"
)

func TestSetTraceKeepsExistingID(t *testing.T) {
	ctx := WithIncomingTrace(context.Background(), "incoming")
	ctx = SetTrace(ctx)
	if got := GetTraceId(ctx); got != "incoming" {
		t.Fatalf("got %s", got)
	}
	if ctx.Value(TraceId) != "incoming" {
		t.Fatalf("legacy key missing: %v", ctx.Value(TraceId))
	}
}

func TestGetTraceIdReadsLegacyStringKey(t *testing.T) {
	ctx := context.WithValue(context.Background(), TraceId, "legacy")
	if got := GetTraceId(ctx); got != "legacy" {
		t.Fatalf("got %s", got)
	}
}

func TestGetMqTraceInfoKeepsOriginalOnError(t *testing.T) {
	msg := []byte("not-json")
	ctx, got := GetMqTraceInfo(context.Background(), msg)
	if string(got) != string(msg) {
		t.Fatalf("payload dropped: %q", got)
	}
	if GetTraceId(ctx) != "" {
		t.Fatalf("unexpected trace %s", GetTraceId(ctx))
	}
}

func TestSetMqTraceInfoRoundTrip(t *testing.T) {
	ctx := WithIncomingTrace(nil, "mq-trace")
	wrapped := SetMqTraceInfo(ctx, []byte("hello"))
	gotCtx, payload := GetMqTraceInfo(context.Background(), wrapped)
	if string(payload) != "hello" {
		t.Fatalf("payload %q", payload)
	}
	if GetTraceId(gotCtx) != "mq-trace" {
		t.Fatalf("trace %s", GetTraceId(gotCtx))
	}
}
