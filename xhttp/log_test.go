package xhttp

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cloudwego/hertz/pkg/protocol"
	"github.com/l417325749/go-basic/internal/defaults"
	"github.com/l417325749/go-basic/xlog"
	"github.com/l417325749/go-basic/xtrace"
	"github.com/rs/zerolog"
)

func TestHTTPLogsOmitBodyAndErrorDetails(t *testing.T) {
	var logs bytes.Buffer
	defaults.Publish(&defaults.Resources{"logger": &xlog.Output{Logger: zerolog.New(&logs)}})
	t.Cleanup(func() { defaults.Publish(nil) })
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"payload":"private-response"}`))
	}))
	defer srv.Close()
	endpoint := srv.URL + "?Token=private-token"
	body := map[string]string{"payload": "private-request"}
	ctx := xtrace.WithIncomingTrace(t.Context(), "http-test")
	if _, err := NewFastHttpBuilder().Build().Post(ctx).URL(endpoint).Body(body).DoResponse(); err != nil {
		t.Fatal(err)
	}
	req := DefaultRestyClient.R().SetContext(ctx).SetBody(body)
	if _, err := req.Post(endpoint); err != nil {
		t.Fatal(err)
	}
	logResty(req, nil, errors.New("private-error"))
	hertz, err := OpenHertz(func(string) any { return nil })
	if err != nil {
		t.Fatal(err)
	}
	defer hertz.Close()
	hreq, hresp := protocol.AcquireRequest(), protocol.AcquireResponse()
	defer protocol.ReleaseRequest(hreq)
	defer protocol.ReleaseResponse(hresp)
	hreq.SetRequestURI(endpoint)
	hreq.SetMethod("POST")
	hreq.SetBodyString(`{"payload":"private-request"}`)
	if err := hertz.Client.Do(ctx, hreq, hresp); err != nil {
		t.Fatal(err)
	}
	log := logs.String()
	if strings.Count(log, `"method":"POST"`) != 4 || strings.Count(log, `"statusCode":200`) != 3 {
		t.Fatalf("missing request metadata: %s", log)
	}
	for _, unexpected := range []string{"reqBody", "respBody", "private-"} {
		if strings.Contains(log, unexpected) {
			t.Fatalf("unexpected log content %q: %s", unexpected, log)
		}
	}
}

func TestLogBodyRedactsBeforeTruncating(t *testing.T) {
	log := logBody([]byte(`{"nested":[{"Password":"hidden"}],"label":"visible"}`))
	if !strings.Contains(log, "visible") || !strings.Contains(log, "***") || strings.Contains(log, "hidden") {
		t.Fatalf("body log = %q", log)
	}
	larger := logBody([]byte(`{"label":"` + strings.Repeat("a", 3000) + `","token":"hidden"}`))
	if !strings.HasSuffix(larger, "...(truncated)") || strings.Contains(larger, "hidden") {
		t.Fatalf("invalid truncation, len=%d", len(larger))
	}
	if log := logBody([]byte("plain text")); strings.Contains(log, "plain text") {
		t.Fatalf("unexpected plain text: %q", log)
	}
}
