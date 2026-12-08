package xhttp

import (
	"context"
	"time"

	"github.com/l417325749/go-basic/xlog"
	"github.com/l417325749/go-basic/xtrace"
	"github.com/spf13/cast"
	"resty.dev/v3"
)

var DefaultRestyClient *resty.Client

func init() {
	initDefaultRestyClient()
}

func initDefaultRestyClient() {
	DefaultRestyClient = resty.New().
		SetTimeout(time.Second*10).
		SetHeader("User-Agent", "").
		OnSuccess(func(_ *resty.Client, rr *resty.Response) {
			ctx := context.Background()
			var requestURL string
			var headers any
			var reqBody any
			if rr != nil && rr.Request != nil {
				ctx = rr.Request.Context()
				requestURL = redactURL(rr.Request.URL)
				headers = redactHTTPHeader(rr.Request.Header)
				reqBody = logValue(rr.Request.Body)
			}
			xlog.Debug().Ctx(ctx).
				Float64(xtrace.SingleUseTime, cast.ToFloat64(rr.Duration().Milliseconds())/1000).
				Str("requestURL", requestURL).
				Any("headers", headers).
				Any("reqBody", reqBody).
				Str("respBody", truncateStr(rr.String(), maxLogBody)).
				Int("statusCode", rr.StatusCode()).
				Msg("http_request_ok")
		}).
		OnError(func(req *resty.Request, err error) {
			ctx := context.Background()
			var requestURL string
			var headers any
			var reqBody any
			if req != nil {
				ctx = req.Context()
				requestURL = redactURL(req.URL)
				headers = redactHTTPHeader(req.Header)
				reqBody = logValue(req.Body)
			}
			xlog.Error().Ctx(ctx).
				Err(err).
				Str("requestURL", requestURL).
				Any("headers", headers).
				Any("reqBody", reqBody).
				Msg("http_request_fail")
		})
}
