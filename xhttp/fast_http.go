package xhttp

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"os"
	"time"

	"github.com/bytedance/sonic"
	"github.com/dromara/carbon/v2"
	"github.com/l417325749/go-basic/xlog"
	"github.com/l417325749/go-basic/xtrace"
	"github.com/spf13/cast"
	"github.com/valyala/fasthttp"
)

var headerContentTypeJSON = "application/json"

// RequestConfig 包含 HTTP 请求的配置选项
type RequestConfig struct {
	MaxConnsPerHost     int           // 连接池大小
	Timeout             time.Duration // 超时时间
	MaxIdleConnDuration time.Duration // MaxIdleConnDuration时间后，关闭空闲的活动连接
	ReadTimeout         time.Duration // 读超时时间,不设置read超时,可能会造成连接复用失效
	WriteTimeout        time.Duration // 写超时时间
}

// DefaultRequestConfig 返回默认的请求配置
func DefaultRequestConfig() RequestConfig {
	return RequestConfig{
		MaxConnsPerHost:     256,
		Timeout:             time.Second * 10,
		MaxIdleConnDuration: time.Second * 5,
		ReadTimeout:         time.Second * 10,
		WriteTimeout:        time.Second * 10,
	}
}

// fastHttpClient 封装了 fasthttp.Client 以提供 HTTP 请求功能
type fastHttpClient struct {
	client *fasthttp.Client
}

// fastHttpBuilder 客户端配置构建器（链式配置）
type fastHttpBuilder struct {
	config RequestConfig
}

// NewFastHttpBuilder 初始化客户端构建器
func NewFastHttpBuilder() *fastHttpBuilder {
	return &fastHttpBuilder{
		config: DefaultRequestConfig(),
	}
}

// WithMaxConnsPerHost 配置连接池大小
func (b *fastHttpBuilder) WithMaxConnsPerHost(max int) *fastHttpBuilder {
	b.config.MaxConnsPerHost = max
	return b
}

// WithTimeout 配置超时时间
func (b *fastHttpBuilder) WithTimeout(timeout time.Duration) *fastHttpBuilder {
	b.config.Timeout = timeout
	return b
}

// WithMaxIdleConnDuration 配置空闲连接超时时间
func (b *fastHttpBuilder) WithMaxIdleConnDuration(duration time.Duration) *fastHttpBuilder {
	b.config.MaxIdleConnDuration = duration
	return b
}

// WithReadTimeout 配置读超时时间
func (b *fastHttpBuilder) WithReadTimeout(timeout time.Duration) *fastHttpBuilder {
	b.config.ReadTimeout = timeout
	return b
}

// WithWriteTimeout 配置写超时时间
func (b *fastHttpBuilder) WithWriteTimeout(timeout time.Duration) *fastHttpBuilder {
	b.config.WriteTimeout = timeout
	return b
}

// Build 创建fastHttpClient实例
func (b *fastHttpBuilder) Build() *fastHttpClient {
	client := &fasthttp.Client{
		NoDefaultUserAgentHeader: true,
		MaxConnsPerHost:          b.config.MaxConnsPerHost,
		MaxIdleConnDuration:      b.config.MaxIdleConnDuration,
		ReadTimeout:              b.config.ReadTimeout,
		WriteTimeout:             b.config.WriteTimeout,
	}
	return &fastHttpClient{client: client}
}

// RequestBuilder 请求构建器（链式调用）
type RequestBuilder struct {
	ctx         context.Context
	client      *fastHttpClient
	url         string
	method      string
	queryParams map[string]any
	headers     map[string]any
	body        map[string]any
	files       map[string]string
	timeout     time.Duration
}

// NewRequestBuilder 初始化请求构建器
func (c *fastHttpClient) NewRequest(ctx context.Context) *RequestBuilder {
	return &RequestBuilder{
		ctx:         ctx,
		client:      c,
		queryParams: make(map[string]any),
		headers:     make(map[string]any),
		body:        make(map[string]any),
		files:       make(map[string]string),
	}
}

// URL 设置请求URL
func (b *RequestBuilder) URL(url string) *RequestBuilder {
	b.url = url
	return b
}

// Method 设置请求方法
func (b *RequestBuilder) Method(method string) *RequestBuilder {
	b.method = method
	return b
}

// Header 添加请求头（支持链式多次调用）
func (b *RequestBuilder) Header(key string, value any) *RequestBuilder {
	b.headers[key] = value
	return b
}

// QueryParam 添加查询参数（支持链式多次调用）
func (b *RequestBuilder) QueryParam(key string, value any) *RequestBuilder {
	b.queryParams[key] = value
	return b
}

// Body 添加JSON请求体
func (b *RequestBuilder) Body(data any) *RequestBuilder {
	b.body = cast.ToStringMap(data)
	return b
}

// File 添加上传文件（key为表单字段名，value为文件路径）
func (b *RequestBuilder) File(fieldName, filePath string) *RequestBuilder {
	b.files[fieldName] = filePath
	return b
}

// Timeout 设置请求超时时间
func (b *RequestBuilder) Timeout(timeout time.Duration) *RequestBuilder {
	b.timeout = timeout
	return b
}

// Get 发起GET请求（链式调用入口）
func (c *fastHttpClient) Get(ctx context.Context) *RequestBuilder {
	return c.NewRequest(ctx).Method(fasthttp.MethodGet)
}

// Post 发起POST请求（链式调用入口）
func (c *fastHttpClient) Post(ctx context.Context) *RequestBuilder {
	return c.NewRequest(ctx).Method(fasthttp.MethodPost)
}

// Do 执行请求（最终执行方法）
func (b *RequestBuilder) Do() ([]byte, error) {
	req := fasthttp.AcquireRequest()
	defer fasthttp.ReleaseRequest(req)
	resp := fasthttp.AcquireResponse()
	defer fasthttp.ReleaseResponse(resp)

	req.SetRequestURI(b.url)
	req.Header.SetMethod(b.method)
	if b.timeout > 0 {
		req.SetTimeout(b.timeout)
	}

	// 应用请求头
	b.applyHeaders(req)
	// 应用查询参数
	b.applyQueryParams(req)
	// 应用请求体（根据方法类型处理）
	if err := b.applyBody(req); err != nil {
		return nil, err
	}

	startTime := time.Now()
	if err := b.client.client.Do(req, resp); err != nil {
		xlog.Error().Ctx(b.ctx).
			Str(xtrace.RequestStartTime, carbon.CreateFromStdTime(startTime).ToDateTimeMicroString()).
			Float64(xtrace.SingleUseTime, xtrace.CostTime(startTime)).
			Bytes("requestURL", req.URI().FullURI()).
			Bytes("headers", req.Header.Header()).
			Bytes("reqBody", req.Body()).
			Int("StatusCode", resp.StatusCode()).
			Err(err).
			Msg("http_request_fail")
		return nil, err
	}

	body := resp.Body()
	xlog.Debug().Ctx(b.ctx).
		Str(xtrace.RequestStartTime, carbon.CreateFromStdTime(startTime).ToDateTimeMicroString()).
		Float64(xtrace.SingleUseTime, xtrace.CostTime(startTime)).
		Bytes("requestURL", req.URI().FullURI()).
		Bytes("requestHost", req.Host()).
		Bytes("headers", req.Header.Header()).
		Bytes("reqBody", req.Body()).
		Bytes("respBody", body).
		Int("statusCode", resp.StatusCode()).
		Msg("http_request_ok")
	return body, nil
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
	case fasthttp.MethodPost:
		if len(b.body) > 0 {
			// 检查是否有文件上传
			if len(b.files) > 0 {
				return b.buildMultipartBody(req)
			}
			// 普通JSON或表单数据
			jsonBody, err := sonic.Marshal(b.body)
			if err != nil {
				return err
			}
			req.SetBody(jsonBody)
			req.Header.SetContentType(headerContentTypeJSON)
		}
	case fasthttp.MethodGet:
		// GET请求体无效，忽略body
	default:
		// 其他方法可扩展处理
	}
	return nil
}

func (b *RequestBuilder) buildMultipartBody(req *fasthttp.Request) error {
	payload := &bytes.Buffer{}
	writer := multipart.NewWriter(payload)

	// 处理普通表单字段
	for k, v := range b.body {
		if err := writer.WriteField(k, cast.ToString(v)); err != nil {
			return err
		}
	}

	// 处理文件上传
	for fieldName, filePath := range b.files {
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

		if _, err := io.Copy(w, file); err != nil {
			return err
		}
	}

	req.Header.SetContentType(writer.FormDataContentType())
	return writer.Close()
}

// 使用示例
func Example() {
	client := NewFastHttpBuilder().
		WithMaxConnsPerHost(512).
		WithTimeout(15 * time.Second).
		Build()

	// GET请求链式调用
	_, _ = client.Get(context.Background()).
		URL("https://api.example.com/data").
		Header("Authorization", "Bearer token").
		QueryParam("page", 1).
		QueryParam("size", 20).
		Timeout(10 * time.Second).
		Do()

	// POST JSON请求链式调用
	_, _ = client.Post(context.Background()).
		URL("https://api.example.com/submit").
		Header("Content-Type", "application/json").
		Body(map[string]any{"name": "test", "age": 30}).
		Do()

	// POST 文件上传请求链式调用
	_, _ = client.Post(context.Background()).
		URL("https://api.example.com/upload").
		Header("Authorization", "Bearer token").
		File("file", "/path/to/upload.jpg").
		Body(map[string]any{"description": "test file"}).
		Do()
}
