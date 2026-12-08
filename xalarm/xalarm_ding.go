package xalarm

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/bytedance/sonic"
	"github.com/cloudwego/hertz/pkg/protocol"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"github.com/l417325749/go-basic/xhttp"
	"github.com/l417325749/go-basic/xlog"
	"github.com/l417325749/go-basic/xtrace"
)

type dingBuilder struct {
	*baseBuilder
	timestamp string
}

func newDing(b *baseBuilder) notifier {
	return &dingBuilder{
		baseBuilder: b,
		timestamp:   strconv.FormatInt(time.Now().UnixMilli(), 10),
	}
}

func (d *dingBuilder) SendDo() {
	sign := d.generateSign(d.conf.Secret)

	traceId := xtrace.GetTraceId(d.ctx)
	if traceId == "" {
		traceId = xtrace.NewTraceId()
	}
	payload := map[string]any{
		"msgtype": "markdown",
		"markdown": map[string]any{
			"title": d.title,
			"text": fmt.Sprintf(
				"# <font color=\"#%s\">%s</font>\n---\n- localIp: %s\n- hostName: %s\n- traceId: %s\n- time: %s\n---\n%s",
				dingColor(d.template),
				d.title,
				xtrace.GetHostIP(),
				xtrace.GetHostName(),
				traceId,
				time.Now().Format("2006-01-02 15:04:05"),
				strings.Join(d.warnItems, "\n---"),
			),
		},
	}

	ctx := context.WithoutCancel(d.ctx)
	go d.sendRequest(ctx, d.conf.Token, sign, payload)
}

func dingColor(template string) string {
	switch strings.ToLower(template) {
	case "red":
		return "FF0000"
	case "orange":
		return "FF8C00"
	case "green":
		return "00C853"
	default:
		return strings.TrimPrefix(template, "#")
	}
}

func (d *dingBuilder) generateSign(secret string) string {
	signStr := d.timestamp + "\n" + secret
	h := hmac.New(sha256.New, []byte(secret))
	if _, err := h.Write([]byte(signStr)); err != nil {
		return ""
	}
	return url.QueryEscape(base64.StdEncoding.EncodeToString(h.Sum(nil)))
}

func (d *dingBuilder) sendRequest(ctx context.Context, token, sign string, payload map[string]any) {
	if xhttp.DefaultHertzClient == nil {
		xlog.Error().Ctx(ctx).Msg("hertz client 未初始化，钉钉告警未发送")
		return
	}
	req, res := protocol.AcquireRequest(), protocol.AcquireResponse()
	defer func() {
		protocol.ReleaseRequest(req)
		protocol.ReleaseResponse(res)
	}()

	params := url.Values{
		"access_token": {token},
		"timestamp":    {d.timestamp},
		"sign":         {sign},
	}
	body, err := sonic.Marshal(payload)
	if err != nil {
		xlog.Error().Ctx(ctx).Err(err).Msg("钉钉告警序列化失败")
		return
	}

	req.SetMethod(consts.MethodPost)
	req.Header.SetContentTypeBytes([]byte("application/json"))
	req.Header.SetUserAgentBytes(nil)
	req.SetRequestURI("https://oapi.dingtalk.com/robot/send")
	req.SetQueryString(params.Encode())
	req.SetBody(body)

	if err = xhttp.DefaultHertzClient.DoTimeout(ctx, req, res, time.Second*3); err != nil {
		xlog.Error().Ctx(ctx).Err(err).Msg("钉钉告警发送失败")
		return
	}
	checkBotResponse(ctx, res.StatusCode(), res.Body())
}
