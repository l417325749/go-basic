package xhttp

import (
	"bytes"
	"context"
	"mime/multipart"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/valyala/fasthttp"
)

func TestDoCopiesResponseBody(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &fasthttp.Server{Handler: func(ctx *fasthttp.RequestCtx) {
		ctx.SetStatusCode(fasthttp.StatusTeapot)
		ctx.SetBodyString("hello-body")
	}}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Shutdown() })

	client := NewFastHttpBuilder().WithTimeout(time.Second).Build()
	response, err := client.Get(context.Background()).URL("http://" + ln.Addr().String()).DoResponse()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 20; i++ {
		if _, err := client.Get(context.Background()).URL("http://" + ln.Addr().String()).Do(); err != nil {
			t.Fatal(err)
		}
	}
	if response.StatusCode != fasthttp.StatusTeapot || string(response.Body) != "hello-body" {
		t.Fatalf("unexpected response: %#v", response)
	}
}

func TestDoHonorsContextDeadline(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &fasthttp.Server{Handler: func(ctx *fasthttp.RequestCtx) {
		time.Sleep(300 * time.Millisecond)
		ctx.SetBodyString("late")
	}}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Shutdown() })

	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	client := NewFastHttpBuilder().WithTimeout(time.Second).Build()
	_, err = client.Get(ctx).URL("http://" + ln.Addr().String()).Do()
	if err == nil {
		t.Fatal("expected timeout")
	}
}

func TestCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	client := NewFastHttpBuilder().Build()
	_, err := client.Get(ctx).URL("http://127.0.0.1:1").Do()
	if err == nil {
		t.Fatal("expected canceled context")
	}
}

func TestMultipartBodyIsWritten(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/note.txt"
	if err := os.WriteFile(path, []byte("file-content"), 0o644); err != nil {
		t.Fatal(err)
	}
	client := NewFastHttpBuilder().Build()
	builder := client.Post(context.Background()).
		URL("http://example.com/upload").
		File("file", path).
		Body(map[string]any{"description": "demo"})

	req := fasthttp.AcquireRequest()
	defer fasthttp.ReleaseRequest(req)
	req.Header.SetMethod(fasthttp.MethodPost)
	if err := builder.applyBody(req); err != nil {
		t.Fatal(err)
	}
	body := req.Body()
	if len(body) == 0 {
		t.Fatal("multipart body is empty")
	}
	if !bytes.Contains(body, []byte("file-content")) || !bytes.Contains(body, []byte("demo")) {
		t.Fatalf("body missing fields: %q", body)
	}
	if _, err := multipart.NewReader(bytes.NewReader(body), boundaryOf(req)).ReadForm(1 << 20); err != nil {
		t.Fatal(err)
	}
}

func TestJSONStructBody(t *testing.T) {
	client := NewFastHttpBuilder().Build()
	builder := client.Post(context.Background()).Body(struct {
		Name string `json:"name"`
	}{Name: "ada"})
	req := fasthttp.AcquireRequest()
	defer fasthttp.ReleaseRequest(req)
	req.Header.SetMethod(fasthttp.MethodPost)
	if err := builder.applyBody(req); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(req.Body(), []byte(`"name":"ada"`)) {
		t.Fatalf("body %s", req.Body())
	}
}

func TestBuilderTimeoutIsApplied(t *testing.T) {
	client := NewFastHttpBuilder().WithTimeout(15 * time.Second).Build()
	if client.timeout != 15*time.Second {
		t.Fatalf("timeout %s", client.timeout)
	}
	if client.NewRequest(context.Background()).timeout != 15*time.Second {
		t.Fatal("request did not inherit client timeout")
	}
}

func TestRedactURL(t *testing.T) {
	got := redactURL("https://oapi.dingtalk.com/robot/send?access_token=secret&x=1")
	if strings.Contains(got, "secret") {
		t.Fatalf("token leaked: %s", got)
	}
}

func boundaryOf(req *fasthttp.Request) string {
	ct := string(req.Header.ContentType())
	const key = "boundary="
	i := strings.Index(ct, key)
	if i < 0 {
		return ""
	}
	return ct[i+len(key):]
}
