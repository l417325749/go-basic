package xhttp

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/cloudwego/hertz/pkg/app/client"
	"github.com/cloudwego/hertz/pkg/network/standard"
	"github.com/cloudwego/hertz/pkg/protocol"
	"github.com/dromara/carbon/v2"
	"github.com/hertz-contrib/sse"
	"github.com/l417325749/go-basic/xlog"
	"github.com/l417325749/go-basic/xtrace"
)

var (
	DefaultHertzClient    *client.Client
	DefaultHertzSseClient *sse.Client
	once                  sync.Once
	initErr               error
)

func InitDefaultHertzClient() error {
	once.Do(func() {
		if err := initDefaultHertzClient(); err != nil {
			initErr = err
			return
		}
		initErr = initDefaultHertzSseClient()
	})
	return initErr
}

func initDefaultHertzClient() error {
	var err error
	DefaultHertzClient, err = client.NewClient(
		client.WithDialer(standard.NewDialer()),
		client.WithNoDefaultUserAgentHeader(true),
		client.WithMaxConnWaitTimeout(time.Second*10),
		client.WithMaxConnsPerHost(500),
		client.WithMaxIdleConnDuration(time.Minute),
		client.WithMaxConnDuration(time.Minute),
		client.WithDialTimeout(time.Second*3),
		client.WithClientReadTimeout(time.Second*30),
		client.WithWriteTimeout(time.Second*30),
	)
	if err != nil {
		return err
	}

	DefaultHertzClient.Use(func(next client.Endpoint) client.Endpoint {
		return func(ctx context.Context, req *protocol.Request, resp *protocol.Response) (err error) {
			startTime := time.Now()
			err = next(ctx, req, resp)
			event := xlog.Debug()
			msg := "http_request_ok"
			if err != nil {
				event = xlog.Error().Err(err)
				msg = "http_request_fail"
			}
			event.Ctx(ctx).
				Str(xtrace.RequestStartTime, carbon.CreateFromStdTime(startTime).ToDateTimeMicroString()).
				Float64(xtrace.SingleUseTime, xtrace.CostTime(startTime)).
				Str("requestURL", redactURL(string(req.URI().FullURI()))).
				Str("requestHost", string(req.Host())).
				Str("headers", redactHertzHeaders(&req.Header)).
				Str("reqBody", truncateBytes(req.Body())).
				Str("respBody", truncateBytes(resp.Body())).
				Int("statusCode", resp.StatusCode()).
				Msg(msg)
			return err
		}
	})
	return nil
}

func initDefaultHertzSseClient() error {
	hertzCli, err := client.NewClient(
		client.WithDialer(standard.NewDialer()),
		client.WithDialTimeout(time.Second*3),
		client.WithClientReadTimeout(time.Minute),
		client.WithWriteTimeout(time.Second*30),
	)
	if err != nil {
		return err
	}
	DefaultHertzSseClient, err = sse.NewClientWithOptions(sse.WithHertzClient(hertzCli))
	return err
}

func redactHertzHeaders(h *protocol.RequestHeader) string {
	var b strings.Builder
	h.VisitAll(func(key, value []byte) {
		v := string(value)
		if isSensitiveHeader(string(key)) {
			v = "***"
		}
		b.Write(key)
		b.WriteString(": ")
		b.WriteString(v)
		b.WriteByte('\n')
	})
	return b.String()
}
