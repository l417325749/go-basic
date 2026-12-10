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

func (d *dingBuilder) send(ctx context.Context) error {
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

	params := url.Values{
		"access_token": {d.conf.Token},
		"timestamp":    {d.timestamp},
		"sign":         {sign},
	}
	return sendBot(ctx, "https://oapi.dingtalk.com/robot/send?"+params.Encode(), payload, checkDingResponse)
}

func checkDingResponse(body []byte) error {
	var resp struct {
		ErrCode *int `json:"errcode"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return errors.New("钉钉机器人响应 JSON 无效")
	}
	if resp.ErrCode == nil {
		return errors.New("钉钉机器人响应缺少 errcode")
	}
	if *resp.ErrCode != 0 {
		return fmt.Errorf("钉钉机器人拒绝告警，errcode=%d", *resp.ErrCode)
	}
	return nil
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
	return base64.StdEncoding.EncodeToString(h.Sum(nil))
}
