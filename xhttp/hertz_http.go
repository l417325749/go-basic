package xhttp

import (
	"context"
	"crypto/tls"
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
	clientCfg             = &tls.Config{
		InsecureSkipVerify: true,
	}
	once sync.Once
)

func InitDefaultHertzClient() {
	once.Do(func() {
		initDefaultHertzClient()
		initDefaultHertzSseClient()
	})
}

// https://github.com/cloudwego/hertz-examples/blob/main/client/send_request/main.go
func initDefaultHertzClient() {
	var err error
	DefaultHertzClient, err = client.NewClient(
		client.WithTLSConfig(clientCfg),
		client.WithDialer(standard.NewDialer()),
		client.WithNoDefaultUserAgentHeader(true),
		client.WithMaxConnWaitTimeout(time.Second*10), // sets maximum duration for waiting for a free connection.
		client.WithMaxConnsPerHost(500),               // sets maximum number of connections per host which may be established.
		client.WithMaxIdleConnDuration(time.Minute),   // idle keep-alive connections are closed after this duration.
		client.WithMaxConnDuration(time.Minute),       // keep-alive connections are closed after this duration.
		client.WithDialTimeout(time.Second*3),
		//client.WithClientReadTimeout(time.Minute),
		//client.WithWriteTimeout(time.Minute),
		//client.WithRetryConfig(
		//	retry.WithInitDelay(time.Microsecond*200),
		//	retry.WithMaxDelay(time.Second*3),
		//	retry.WithMaxAttemptTimes(3),
		//	retry.WithMaxJitter(time.Second*5),
		//	retry.WithDelayPolicy()
		//),
	)
	if err != nil {
		panic(err)
	}

	DefaultHertzClient.Use(func(next client.Endpoint) client.Endpoint {
		return func(ctx context.Context, req *protocol.Request, resp *protocol.Response) (err error) {
			startTime := time.Now()
			err = next(ctx, req, resp)

			if err != nil {
				xlog.Error().Ctx(ctx).
					Err(err).
					Str(xtrace.RequestStartTime, carbon.CreateFromStdTime(startTime).ToDateTimeMicroString()).
					Float64(xtrace.SingleUseTime, xtrace.CostTime(startTime)).
					Bytes("requestURL", req.URI().FullURI()).
					Bytes("requestHost", req.Host()).
					Bytes("headers", req.Header.Header()).
					Bytes("reqBody", req.Body()).
					Bytes("respBody", resp.Body()).
					Int("statusCode", resp.StatusCode()).
					Msg("http_request_fail")
				return
			}

			xlog.Debug().Ctx(ctx).
				Str(xtrace.RequestStartTime, carbon.CreateFromStdTime(startTime).ToDateTimeMicroString()).
				Float64(xtrace.SingleUseTime, xtrace.CostTime(startTime)).
				Bytes("requestURL", req.URI().FullURI()).
				Bytes("requestHost", req.Host()).
				Bytes("headers", req.Header.Header()).
				Bytes("reqBody", req.Body()).
				Bytes("respBody", resp.Body()).
				Int("statusCode", resp.StatusCode()).
				Msg("http_request_ok")
			return
		}
	})
}

// https://github.com/hertz-contrib/sse/blob/main/README_CN.md
func initDefaultHertzSseClient() {
	var err error
	hertzCli, err := client.NewClient(client.WithDialer(standard.NewDialer()))
	if err != nil {
		panic(err)
	}
	DefaultHertzSseClient, err = sse.NewClientWithOptions(sse.WithHertzClient(hertzCli))
	if err != nil {
		panic(err)
	}
}
