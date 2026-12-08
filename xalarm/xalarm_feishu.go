package xalarm

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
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

type feishuBuilder struct {
	*baseBuilder
	timestamp string
}

func newFeishu(b *baseBuilder) notifier {
	return &feishuBuilder{
		baseBuilder: b,
		timestamp:   strconv.FormatInt(time.Now().Unix(), 10),
	}
}

func (f *feishuBuilder) SendDo() {
	sign := f.generateSign(f.conf.Secret)

	traceId := xtrace.GetTraceId(f.ctx)
	if traceId == "" {
		traceId = xtrace.NewTraceId()
	}
	payload := map[string]any{
		"timestamp": f.timestamp,
		"sign":      sign,
		"msg_type":  "interactive",
		"card": map[string]any{
			"schema": "2.0",
			"header": map[string]any{
				"title": map[string]string{
					"tag":     "plain_text",
					"content": f.title,
				},
				"template": f.template,
			},
			"body": map[string]any{
				"elements": []map[string]any{
					{
						"tag": "markdown",
						"content": "- localIp: " + xtrace.GetHostIP() + "\n" +
							"- hostName: " + xtrace.GetHostName() + "\n" +
							"- traceId: " + traceId + "\n" +
							"- time: " + time.Now().Format("2006-01-02 15:04:05"),
					},
					{"tag": "hr"},
					{
						"tag":     "markdown",
						"content": strings.Join(f.warnItems, "\n"),
					},
				},
			},
		},
	}

	ctx := context.WithoutCancel(f.ctx)
	go f.sendRequest(ctx, f.conf.Token, payload)
}

func (f *feishuBuilder) generateSign(secret string) string {
	stringToSign := f.timestamp + "\n" + secret
	h := hmac.New(sha256.New, []byte(stringToSign))
	if _, err := h.Write(nil); err != nil {
		return ""
	}
	return base64.StdEncoding.EncodeToString(h.Sum(nil))
}

func (f *feishuBuilder) sendRequest(ctx context.Context, token string, payload map[string]any) {
	if xhttp.DefaultHertzClient == nil {
		xlog.Error().Ctx(ctx).Msg("hertz client 未初始化，飞书告警未发送")
		return
	}
	req, res := protocol.AcquireRequest(), protocol.AcquireResponse()
	defer func() {
		protocol.ReleaseRequest(req)
		protocol.ReleaseResponse(res)
	}()

	body, err := sonic.Marshal(payload)
	if err != nil {
		xlog.Error().Ctx(ctx).Err(err).Msg("飞书告警序列化失败")
		return
	}

	req.SetMethod(consts.MethodPost)
	req.Header.SetContentTypeBytes([]byte("application/json"))
	req.Header.SetUserAgentBytes(nil)
	req.SetRequestURI("https://open.feishu.cn/open-apis/bot/v2/hook/" + token)
	req.SetBody(body)

	if err = xhttp.DefaultHertzClient.DoTimeout(ctx, req, res, time.Second*3); err != nil {
		xlog.Error().Ctx(ctx).Err(err).Msg("飞书告警发送失败")
		return
	}
	checkBotResponse(ctx, res.StatusCode(), res.Body())
}
