package xhttp

import (
	"time"

	"github.com/l417325749/go-basic/xlog"
	"github.com/l417325749/go-basic/xtrace"
	"github.com/spf13/cast"
	"resty.dev/v3"
)

var (
	DefaultRestyClient *resty.Client
)

func init() {
	initDefaultRestyClient()
}

func initDefaultRestyClient() {
	DefaultRestyClient = resty.New().
		SetTimeout(time.Second*10).
		//SetRetryCount(1).
		//SetAllowNonIdempotentRetry(true).
		//SetRetryWaitTime(1 * time.Second).
		//SetRetryMaxWaitTime(5 * time.Second). // 最大等待时间（指数退避）
		//AddRetryConditions(func(r *resty.Response, err error) bool {
		//	fmt.Println("⚠️ checking retry condition")
		//	return false
		//}).
		SetHeader("User-Agent", "").
		OnSuccess(func(rc *resty.Client, rr *resty.Response) {
			rr.Result()
			xlog.Debug().Ctx(rc.Context()).
				Float64(xtrace.SingleUseTime, cast.ToFloat64(rr.Duration().Milliseconds())/1000).
				Str("requestURL", rr.Request.URL).
				Any("headers", rr.Request.Header).
				Any("reqBody", rr.Request.Body).
				Str("respBody", rr.String()).
				Int("statusCode", rr.StatusCode()).
				Msg("http_request_ok")
		}).
		OnError(func(rc *resty.Request, err error) {
			xlog.Error().Ctx(rc.Context()).
				Err(err).
				Str("requestURL", rc.URL).
				Any("headers", rc.Header).
				Any("reqBody", rc.Body).
				Msg("http_request_fail")
		})
}
