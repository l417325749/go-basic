package xhttp

import (
	"context"
	"errors"
	"time"

	"github.com/l417325749/go-basic/xlog"
	"github.com/l417325749/go-basic/xtrace"
	"resty.dev/v3"
)

var DefaultRestyClient = resty.New().
	SetTimeout(10*time.Second).
	SetHeader("User-Agent", "").
	OnSuccess(func(_ *resty.Client, response *resty.Response) {
		logResty(response.Request, response, nil)
	}).
	OnError(func(request *resty.Request, err error) {
		var response *resty.Response
		var wrapped *resty.ResponseError
		if errors.As(err, &wrapped) {
			response = wrapped.Response
			err = wrapped.Err
		}
		logResty(request, response, err)
	})

func logResty(request *resty.Request, response *resty.Response, err error) {
	event := xlog.Debug()
	message := "http_request_ok"
	if err != nil {
		event = xlog.Error().Str("error_type", errorType(err))
		message = "http_request_fail"
	}
	if !event.Enabled() {
		return
	}
	ctx := context.Background()
	bodyEnabled := defaultLogBody()
	var duration time.Duration
	var status int
	if request != nil {
		ctx = request.Context()
		event.Str("requestURL", redactURL(request.URL)).Str("method", request.Method)
		if !request.Time.IsZero() {
			duration = time.Since(request.Time)
		}
		if bodyEnabled {
			event.Str("reqBody", logValue(request.Body))
		}
	}
	if response != nil {
		duration, status = response.Duration(), response.StatusCode()
		if bodyEnabled {
			event.Str("respBody", logBody(response.Bytes()))
		}
	}
	event.Ctx(ctx).Float64(xtrace.SingleUseTime, duration.Seconds()).
		Int("statusCode", status).Msg(message)
}
