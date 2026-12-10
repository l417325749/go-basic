package xalarm

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSendBotResults(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
			t.Error("expected JSON POST")
		}
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	err := sendBot(t.Context(), srv.URL, map[string]any{"text": "alarm"}, func([]byte) error {
		t.Fatal("unexpected response validation for HTTP 503")
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "503") {
		t.Fatalf("sendBot = %v, want HTTP 503 error", err)
	}
}

func TestCheckBotResponses(t *testing.T) {
	for _, tc := range []struct {
		name  string
		check func([]byte) error
		body  string
		want  string
	}{
		{"ding success", checkDingResponse, `{"errcode":0,"errmsg":"ok"}`, ""},
		{"ding failure", checkDingResponse, `{"errcode":310000,"errmsg":"sign not match"}`, "errcode=310000"},
		{"ding missing code", checkDingResponse, `{"code":0}`, "缺少 errcode"},
		{"ding null code", checkDingResponse, `{"errcode":null}`, "缺少 errcode"},
		{"feishu success", checkFeishuResponse, `{"code":0,"msg":"success","data":{},"StatusCode":0,"StatusMessage":"success"}`, ""},
		{"feishu failure", checkFeishuResponse, `{"code":9499,"msg":"Bad Request","StatusCode":0}`, "code=9499"},
		{"feishu legacy success", checkFeishuResponse, `{"StatusCode":0,"StatusMessage":"success"}`, ""},
		{"feishu legacy failure", checkFeishuResponse, `{"StatusCode":1,"StatusMessage":"failure"}`, "StatusCode=1"},
		{"feishu missing code", checkFeishuResponse, `{"errcode":0}`, "缺少 code"},
		{"feishu invalid code", checkFeishuResponse, `{"code":"0"}`, "JSON"},
		{"feishu empty body", checkFeishuResponse, "", "JSON"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.check([]byte(tc.body))
			if tc.want == "" {
				if err != nil {
					t.Fatalf("got %v, want success", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want error containing %q", err, tc.want)
			}
		})
	}
}

func TestSendBotCancelsInFlight(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-release
	}))
	defer srv.Close()
	defer close(release)
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	result := make(chan error, 1)
	go func() { result <- sendBot(ctx, srv.URL, nil, checkDingResponse) }()
	select {
	case <-started:
		cancel()
	case <-ctx.Done():
		t.Fatal("request did not reach the test server")
	}
	if err := <-result; !errors.Is(err, context.Canceled) {
		t.Fatalf("sendBot = %v", err)
	}
}
