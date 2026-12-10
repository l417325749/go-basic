package xhttp

import (
	"context"
	"sync"
	"time"

	"github.com/cloudwego/hertz/pkg/app/client"
	"github.com/cloudwego/hertz/pkg/network/standard"
	"github.com/cloudwego/hertz/pkg/protocol"
	"github.com/dromara/carbon/v2"
	"github.com/hertz-contrib/sse"
	"github.com/l417325749/go-basic/xconf"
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
		clients, err := OpenHertz(xconf.Get)
		if err == nil {
			clients.Install()
		}
		initErr = err
	})
	return initErr
}

// HertzClients owns the HTTP and SSE transports for a runtime.
type HertzClients struct {
	Client       *client.Client
	SSE          *sse.Client
	sseTransport *client.Client
}

func (c *HertzClients) Close() error {
	c.Client.CloseIdleConnections()
	c.sseTransport.CloseIdleConnections()
	return nil
}

// Install publishes the compatibility variables during application startup.
func (c *HertzClients) Install() func() {
	previous, previousSSE := DefaultHertzClient, DefaultHertzSseClient
	DefaultHertzClient, DefaultHertzSseClient = c.Client, c.SSE
	return func() {
		DefaultHertzClient, DefaultHertzSseClient = previous, previousSSE
	}
}

// OpenHertz builds the transports without changing global clients.
func OpenHertz(get func(string) any) (*HertzClients, error) {
	httpClient, err := client.NewClient(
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
		return nil, err
	}

	httpClient.Use(func(next client.Endpoint) client.Endpoint {
		return func(ctx context.Context, req *protocol.Request, resp *protocol.Response) (err error) {
			startTime := time.Now()
			err = next(ctx, req, resp)
			event := xlog.Debug()
			status, msg := resp.StatusCode(), "http_request_ok"
			if err != nil {
				event = xlog.Error().Str("error_type", errorType(err))
				status, msg = 0, "http_request_fail"
			}
			if event.Enabled() && logBodyEnabled(get) {
				event.Str("reqBody", logBody(req.Body())).Str("respBody", logBody(resp.Body()))
			}
			event.Ctx(ctx).
				Str(xtrace.RequestStartTime, carbon.CreateFromStdTime(startTime).ToDateTimeMicroString()).
				Float64(xtrace.SingleUseTime, xtrace.CostTime(startTime)).
				Str("requestURL", redactURL(string(req.URI().FullURI()))).
				Bytes("method", req.Method()).
				Int("statusCode", status).
				Msg(msg)
			return err
		}
	})
	hertzCli, err := client.NewClient(
		client.WithDialer(standard.NewDialer()),
		client.WithDialTimeout(time.Second*3),
		client.WithClientReadTimeout(time.Minute),
		client.WithWriteTimeout(time.Second*30),
	)
	if err != nil {
		httpClient.CloseIdleConnections()
		return nil, err
	}
	sseClient, err := sse.NewClientWithOptions(sse.WithHertzClient(hertzCli))
	if err != nil {
		httpClient.CloseIdleConnections()
		hertzCli.CloseIdleConnections()
		return nil, err
	}
	return &HertzClients{Client: httpClient, SSE: sseClient, sseTransport: hertzCli}, nil
}
