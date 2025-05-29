package xalarm

import (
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
	hostName := xtrace.GetHostName()
	localIp := xtrace.GetHostIP()
	currentTime := time.Now().Format("2006-01-02 15:04:05")

	payload := map[string]any{
		"msgtype": "markdown",
		"markdown": map[string]any{
			"title": d.title,
			"text": fmt.Sprintf(
				"# <font color=\"#%s\">%s</font>\n---\n- localIp: %s\n- hostName: %s\n- traceId: %s\n- time: %s\n---\n%s",
				d.template,
				d.title,
				localIp,
				hostName,
				traceId,
				currentTime,
				strings.Join(d.warnItems, "\n---"),
			),
		},
	}

	go d.sendRequest(d.conf.Token, sign, payload)
}

func (d *dingBuilder) generateSign(secret string) string {
	signStr := d.timestamp + "\n" + secret
	h := hmac.New(sha256.New, []byte(secret))
	if _, err := h.Write([]byte(signStr)); err != nil {
		return ""
	}
	raw := h.Sum(nil)
	base64Sign := base64.StdEncoding.EncodeToString(raw)
	return url.QueryEscape(base64Sign)
}

func (d *dingBuilder) sendRequest(token, sign string, payload map[string]any) {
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

	body, _ := sonic.Marshal(payload)

	req.SetMethod(consts.MethodPost)
	req.Header.SetContentTypeBytes([]byte("application/json"))
	req.Header.Add("timestamp", d.timestamp)
	req.Header.Add("sign", sign)
	req.Header.SetUserAgentBytes(nil)
	req.SetRequestURI("https://oapi.dingtalk.com/robot/send")
	req.SetQueryString(params.Encode())
	req.SetBody(body)

	err := xhttp.DefaultHertzClient.DoTimeout(d.ctx, req, res, time.Second*3)
	if err != nil {
		fmt.Println(err)
	}
}
