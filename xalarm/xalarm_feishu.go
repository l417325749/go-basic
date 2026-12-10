package xalarm

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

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

func (f *feishuBuilder) send(ctx context.Context) error {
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

	return sendBot(ctx, "https://open.feishu.cn/open-apis/bot/v2/hook/"+url.PathEscape(f.conf.Token), payload, checkFeishuResponse)
}

func checkFeishuResponse(body []byte) error {
	var resp struct {
		Code       *int `json:"code"`
		StatusCode *int `json:"StatusCode"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return errors.New("飞书机器人响应 JSON 无效")
	}
	if resp.Code != nil {
		if *resp.Code != 0 {
			return fmt.Errorf("飞书机器人拒绝告警，code=%d", *resp.Code)
		}
		return nil
	}
	if resp.StatusCode == nil {
		return errors.New("飞书机器人响应缺少 code 或 StatusCode")
	}
	if *resp.StatusCode != 0 {
		return fmt.Errorf("飞书机器人拒绝告警，StatusCode=%d", *resp.StatusCode)
	}
	return nil
}

func (f *feishuBuilder) generateSign(secret string) string {
	stringToSign := f.timestamp + "\n" + secret
	h := hmac.New(sha256.New, []byte(stringToSign))
	if _, err := h.Write(nil); err != nil {
		return ""
	}
	return base64.StdEncoding.EncodeToString(h.Sum(nil))
}
