package xalarm

import (
	"context"
	"fmt"
	"strings"

	"github.com/bytedance/sonic"
	"github.com/l417325749/go-basic/xconf"
	"github.com/l417325749/go-basic/xlog"
	"github.com/mitchellh/mapstructure"
)

type config struct {
	Enabled bool   `mapstructure:"enabled" json:"enabled"`
	Token   string `mapstructure:"token" json:"token"`
	Type    string `mapstructure:"type" json:"type"`
	Secret  string `mapstructure:"secret" json:"secret"`
}

type baseBuilder struct {
	ctx               context.Context
	group             string
	title             string
	template          string
	warnItemsOriginal []any
	warnItems         []string
	conf              config
}

func New(ctx context.Context) *baseBuilder {
	if ctx == nil {
		ctx = context.Background()
	}
	return &baseBuilder{
		ctx:      ctx,
		group:    "default",
		template: "red",
	}
}

func (b *baseBuilder) SetTitle(title string) *baseBuilder {
	b.title = title
	return b
}

func (b *baseBuilder) AppendItem(message map[string]any, title string) *baseBuilder {
	b.warnItemsOriginal = append(b.warnItemsOriginal, title, message)
	b.warnItems = append(b.warnItems, combiningItem(message, title))
	return b
}

func (b *baseBuilder) logDebug() {
	xlog.Debug().Ctx(b.ctx).
		Str("title", b.title).
		Strs("warnItems", b.warnItems).
		Msg("alarm_skipped")
}

func (b *baseBuilder) Send() {
	cfg, ok, err := resolveAlarm(xconf.Get("alarm"), b.group)
	if err != nil {
		xlog.Error().Ctx(b.ctx).Err(err).Str("group", b.group).Msg("告警配置解析失败")
		return
	}
	if !ok {
		b.logDebug()
		return
	}
	b.conf = cfg
	factory, found := notifierFactories[b.conf.Type]
	if !found {
		xlog.Error().Ctx(b.ctx).Str("type", b.conf.Type).Msg("未知告警类型")
		return
	}
	factory(b).SendDo()
}

func resolveAlarm(raw any, group string) (config, bool, error) {
	if raw == nil {
		return config{}, false, nil
	}
	var alarmGroup map[string]config
	if err := mapstructure.Decode(raw, &alarmGroup); err != nil {
		return config{}, false, err
	}
	alarmConf, exist := alarmGroup[group]
	if !exist || !alarmConf.Enabled {
		return alarmConf, false, nil
	}
	return alarmConf, true, nil
}

func (b *baseBuilder) SetCtx(ctx context.Context) *baseBuilder {
	if ctx == nil {
		ctx = context.Background()
	}
	b.ctx = ctx
	return b
}

func (b *baseBuilder) SetGroup(group string) *baseBuilder {
	b.group = group
	return b
}

func (b *baseBuilder) SetTemplateRed() *baseBuilder {
	b.template = "red"
	return b
}

func (b *baseBuilder) SetTemplateOrange() *baseBuilder {
	b.template = "orange"
	return b
}

func (b *baseBuilder) SetTemplateGreen() *baseBuilder {
	b.template = "green"
	return b
}

type botResp struct {
	ErrCode int    `json:"errcode"`
	ErrMsg  string `json:"errmsg"`
	Code    int    `json:"code"`
	Msg     string `json:"msg"`
}

func checkBotResponse(ctx context.Context, status int, body []byte) {
	if status < 200 || status >= 300 {
		xlog.Error().Ctx(ctx).Int("status", status).Str("body", string(body)).Msg("告警发送失败")
		return
	}
	var br botResp
	if len(body) == 0 {
		return
	}
	if err := sonic.Unmarshal(body, &br); err != nil {
		xlog.Error().Ctx(ctx).Err(err).Str("body", string(body)).Msg("告警响应解析失败")
		return
	}
	if br.ErrCode != 0 || br.Code != 0 {
		xlog.Error().Ctx(ctx).
			Int("errcode", br.ErrCode).
			Str("errmsg", br.ErrMsg).
			Int("code", br.Code).
			Str("msg", br.Msg).
			Msg("告警发送失败")
	}
}

func combiningItem(message map[string]any, title string) string {
	var builder strings.Builder
	if title != "" {
		builder.WriteString("\n# ")
		builder.WriteString(title)
	}
	for k1, m1 := range message {
		var m1Str string
		switch v := m1.(type) {
		case []any, map[string]any:
			encoded, err := sonic.MarshalString(v)
			if err != nil {
				m1Str = fmt.Sprintf("Error encoding JSON: %v", err)
			} else {
				m1Str = encoded
			}
		default:
			m1Str = fmt.Sprintf("%v", v)
		}
		builder.WriteString("\n- ")
		builder.WriteString(k1)
		builder.WriteString(": ")
		builder.WriteString(m1Str)
	}
	return builder.String()
}
