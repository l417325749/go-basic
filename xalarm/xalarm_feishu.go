package xalarm

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/bytedance/sonic"
	"github.com/cloudwego/hertz/pkg/protocol"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"github.com/l417325749/go-basic/xhttp"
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
	hostName := xtrace.GetHostName()
	localIp := xtrace.GetHostIP()
	currentTime := time.Now().Format("2006-01-02 15:04:05")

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
						"content": "- localIp: " + localIp + "\n" +
							"- hostName: " + hostName + "\n" +
							"- traceId: " + traceId + "\n" +
							"- time: " + currentTime,
					},
					{"tag": "hr"},
					{
						"tag":     "markdown",
						"content": strings.Join(f.warnItems, "\n"), // 保持列表格式
					},
				},
			},
		},
	}

	go f.sendRequest(f.conf.Token, sign, payload)
}

func (f *feishuBuilder) generateSign(secret string) string {
	stringToSign := f.timestamp + "\n" + secret
	var data []byte
	h := hmac.New(sha256.New, []byte(stringToSign))
	if _, err := h.Write(data); err != nil {
		return ""
	}
	return base64.StdEncoding.EncodeToString(h.Sum(nil))
}

func (f *feishuBuilder) sendRequest(token, sign string, payload map[string]any) {
	reqOne := protocol.AcquireRequest()
	defer func() {
		protocol.ReleaseRequest(reqOne)
	}()

	body, _ := sonic.Marshal(payload)

	reqOne.SetMethod(consts.MethodPost)                           // set request method
	reqOne.Header.SetContentTypeBytes([]byte("application/json")) // set request header
	reqOne.Header.Add("timestamp", f.timestamp)                   // set request header
	reqOne.Header.Add("sign", sign)                               // set request header
	reqOne.Header.SetUserAgentBytes(nil)
	reqOne.SetRequestURI("https://open.feishu.cn/open-apis/bot/v2/hook/" + token) // set request url
	reqOne.SetBody(body)

	resOne := protocol.AcquireResponse()
	defer func() {
		protocol.ReleaseResponse(resOne)
	}()
	err := xhttp.DefaultHertzClient.DoTimeout(f.ctx, reqOne, resOne, time.Second*3)
	if err != nil {
		fmt.Println(err)
	}
}
