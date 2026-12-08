package xhttp

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"mime/multipart"
	"os"
	"strings"
	"time"

	"github.com/bytedance/sonic"
	"github.com/dromara/carbon/v2"
	"github.com/l417325749/go-basic/xlog"
	"github.com/l417325749/go-basic/xtrace"
	"github.com/spf13/cast"
	"github.com/valyala/fasthttp"
)

var headerContentTypeJSON = "application/json"

type RequestConfig struct {
	MaxConnsPerHost     int
	Timeout             time.Duration
	MaxIdleConnDuration time.Duration
	ReadTimeout         time.Duration
	WriteTimeout        time.Duration
}

func DefaultRequestConfig() RequestConfig {
	return RequestConfig{
		MaxConnsPerHost:     256,
		Timeout:             time.Second * 10,
		MaxIdleConnDuration: time.Second * 5,
		ReadTimeout:         time.Second * 10,
		WriteTimeout:        time.Second * 10,
	}
}

type fastHttpClient struct {
	client  *fasthttp.Client
	timeout time.Duration
}

type fastHttpBuilder struct {
	config RequestConfig
}

func NewFastHttpBuilder() *fastHttpBuilder {
	return &fastHttpBuilder{config: DefaultRequestConfig()}
}

func (b *fastHttpBuilder) WithMaxConnsPerHost(max int) *fastHttpBuilder {
	b.config.MaxConnsPerHost = max
	return b
}

func (b *fastHttpBuilder) WithTimeout(timeout time.Duration) *fastHttpBuilder {
	b.config.Timeout = timeout
	return b
}

func (b *fastHttpBuilder) WithMaxIdleConnDuration(duration time.Duration) *fastHttpBuilder {
	b.config.MaxIdleConnDuration = duration
	return b
}

func (b *fastHttpBuilder) WithReadTimeout(timeout time.Duration) *fastHttpBuilder {
	b.config.ReadTimeout = timeout
	return b
}

func (b *fastHttpBuilder) WithWriteTimeout(timeout time.Duration) *fastHttpBuilder {
	b.config.WriteTimeout = timeout
	return b
}

func (b *fastHttpBuilder) Build() *fastHttpClient {
	client := &fasthttp.Client{
		NoDefaultUserAgentHeader: true,
		MaxConnsPerHost:          b.config.MaxConnsPerHost,
		MaxIdleConnDuration:      b.config.MaxIdleConnDuration,
		ReadTimeout:              b.config.ReadTimeout,
		WriteTimeout:             b.config.WriteTimeout,
	}
	return &fastHttpClient{client: client, timeout: b.config.Timeout}
}

type RequestBuilder struct {
	ctx         context.Context
	client      *fastHttpClient
	url         string
	method      string
	queryParams map[string]any
	headers     map[string]any
	body        any
	bodySet     bool
	files       map[string]string
	timeout     time.Duration
}

func (c *fastHttpClient) NewRequest(ctx context.Context) *RequestBuilder {
	if ctx == nil {
		ctx = context.Background()
	}
	return &RequestBuilder{
		ctx:         ctx,
		client:      c,
		queryParams: make(map[string]any),
		headers:     make(map[string]any),
		files:       make(map[string]string),
		timeout:     c.timeout,
	}
}

func (b *RequestBuilder) URL(url string) *RequestBuilder {
	b.url = url
	return b
}

func (b *RequestBuilder) Method(method string) *RequestBuilder {
	b.method = method
	return b
}

func (b *RequestBuilder) Header(key string, value any) *RequestBuilder {
	b.headers[key] = value
	return b
}

func (b *RequestBuilder) QueryParam(key string, value any) *RequestBuilder {
	b.queryParams[key] = value
	return b
}

func (b *RequestBuilder) Body(data any) *RequestBuilder {
	b.body = data
	b.bodySet = true
	return b
}

func (b *RequestBuilder) File(fieldName, filePath string) *RequestBuilder {
	b.files[fieldName] = filePath
	return b
}

func (b *RequestBuilder) Timeout(timeout time.Duration) *RequestBuilder {
	b.timeout = timeout
	return b
}

func (c *fastHttpClient) Get(ctx context.Context) *RequestBuilder {
	return c.NewRequest(ctx).Method(fasthttp.MethodGet)
}

func (c *fastHttpClient) Post(ctx context.Context) *RequestBuilder {
	return c.NewRequest(ctx).Method(fasthttp.MethodPost)
}

func (b *RequestBuilder) Do() ([]byte, error) {
	req := fasthttp.AcquireRequest()
	defer fasthttp.ReleaseRequest(req)
	resp := fasthttp.AcquireResponse()
	defer fasthttp.ReleaseResponse(resp)

	req.SetRequestURI(b.url)
	req.Header.SetMethod(b.method)
	b.applyHeaders(req)
	b.applyQueryParams(req)
	if err := b.applyBody(req); err != nil {
		return nil, err
	}

	startTime := time.Now()
	if err := b.do(req, resp); err != nil {
		xlog.Error().Ctx(b.ctx).
			Str(xtrace.RequestStartTime, carbon.CreateFromStdTime(startTime).ToDateTimeMicroString()).
			Float64(xtrace.SingleUseTime, xtrace.CostTime(startTime)).
			Str("requestURL", redactURL(string(req.URI().FullURI()))).
			Str("headers", redactFastHeaders(&req.Header)).
			Str("reqBody", truncateBytes(req.Body())).
			Int("statusCode", resp.StatusCode()).
			Err(err).
			Msg("http_request_fail")
		return nil, err
	}

	body := append([]byte(nil), resp.Body()...)
	xlog.Debug().Ctx(b.ctx).
		Str(xtrace.RequestStartTime, carbon.CreateFromStdTime(startTime).ToDateTimeMicroString()).
		Float64(xtrace.SingleUseTime, xtrace.CostTime(startTime)).
		Str("requestURL", redactURL(string(req.URI().FullURI()))).
		Bytes("requestHost", req.Host()).
		Str("headers", redactFastHeaders(&req.Header)).
		Str("reqBody", truncateBytes(req.Body())).
		Str("respBody", truncateBytes(body)).
		Int("statusCode", resp.StatusCode()).
		Msg("http_request_ok")
	return body, nil
}

func (b *RequestBuilder) do(req *fasthttp.Request, resp *fasthttp.Response) error {
	ctx := b.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	timeout := b.timeout
	deadline, hasDeadline := ctx.Deadline()
	switch {
	case timeout > 0 && hasDeadline:
		if until := time.Until(deadline); until < timeout {
			timeout = until
		}
		if timeout <= 0 {
			return context.DeadlineExceeded
		}
		return b.client.client.DoTimeout(req, resp, timeout)
	case timeout > 0:
		return b.client.client.DoTimeout(req, resp, timeout)
	case hasDeadline:
		return b.client.client.DoDeadline(req, resp, deadline)
	default:
		return b.client.client.Do(req, resp)
	}
}

func (b *RequestBuilder) applyHeaders(req *fasthttp.Request) {
	for k, v := range b.headers {
		req.Header.Set(k, cast.ToString(v))
	}
}

func (b *RequestBuilder) applyQueryParams(req *fasthttp.Request) {
	queryArgs := req.URI().QueryArgs()
	for k, v := range b.queryParams {
		queryArgs.Add(k, cast.ToString(v))
	}
}

func (b *RequestBuilder) applyBody(req *fasthttp.Request) error {
	switch b.method {
	case fasthttp.MethodGet, fasthttp.MethodHead:
		return nil
	}
	if len(b.files) > 0 {
		return b.buildMultipartBody(req)
	}
	if !b.bodySet || b.body == nil {
		return nil
	}
	jsonBody, err := sonic.Marshal(b.body)
	if err != nil {
		return err
	}
	req.SetBody(jsonBody)
	if len(req.Header.ContentType()) == 0 {
		req.Header.SetContentType(headerContentTypeJSON)
	}
	return nil
}

func (b *RequestBuilder) buildMultipartBody(req *fasthttp.Request) error {
	fields, err := formFields(b.body, b.bodySet)
	if err != nil {
		return err
	}

	payload := &bytes.Buffer{}
	writer := multipart.NewWriter(payload)
	for k, v := range fields {
		if err := writer.WriteField(k, cast.ToString(v)); err != nil {
			return err
		}
	}
	for fieldName, filePath := range b.files {
		if err := writeFormFile(writer, fieldName, filePath); err != nil {
			return err
		}
	}
	req.Header.SetContentType(writer.FormDataContentType())
	if err := writer.Close(); err != nil {
		return err
	}
	req.SetBody(payload.Bytes())
	return nil
}

func formFields(body any, bodySet bool) (map[string]any, error) {
	if !bodySet || body == nil {
		return map[string]any{}, nil
	}
	if fields := cast.ToStringMap(body); len(fields) > 0 {
		return fields, nil
	}
	raw, err := sonic.Marshal(body)
	if err != nil {
		return nil, err
	}
	var fields map[string]any
	if err := sonic.Unmarshal(raw, &fields); err != nil {
		return nil, fmt.Errorf("multipart 字段需要对象: %w", err)
	}
	if fields == nil {
		fields = map[string]any{}
	}
	return fields, nil
}

func writeFormFile(writer *multipart.Writer, fieldName, filePath string) error {
	file, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer file.Close()

	fileInfo, err := file.Stat()
	if err != nil {
		return err
	}
	w, err := writer.CreateFormFile(fieldName, fileInfo.Name())
	if err != nil {
		return err
	}
	_, err = io.Copy(w, file)
	return err
}

func redactFastHeaders(h *fasthttp.RequestHeader) string {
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
