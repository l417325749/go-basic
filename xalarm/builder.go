package xalarm

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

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
	ctx       context.Context
	group     string
	title     string
	template  string
	warnItems []string
	conf      config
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
	b.warnItems = append(b.warnItems, combiningItem(message, title))
	return b
}

func (b *baseBuilder) logDebug() {
	xlog.Debug().Ctx(b.ctx).Str("group", b.group).Msg("alarm_skipped")
}

func (b *baseBuilder) Send() {
	ctx := context.WithoutCancel(b.ctx)
	job, err := b.prepare(ctx)
	if err != nil {
		xlog.Error().Ctx(ctx).Err(err).Str("group", b.group).Msg("告警发送失败")
		return
	}
	if job != nil {
		go func() {
			if err := job.send(ctx); err != nil {
				xlog.Error().Ctx(ctx).Err(err).Msg("告警发送失败")
			}
		}()
	}
}

// SendContext sends an enabled alarm and reports delivery errors.
func (b *baseBuilder) SendContext(ctx context.Context) error {
	if ctx == nil {
		ctx = b.ctx
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	job, err := b.prepare(ctx)
	if err != nil || job == nil {
		return err
	}
	return job.send(ctx)
}

func (b *baseBuilder) prepare(ctx context.Context) (notifier, error) {
	cfg, ok, err := resolveAlarm(xconf.Get("alarm"), b.group)
	if err != nil {
		return nil, fmt.Errorf("解析告警配置: %w", err)
	}
	if !ok {
		b.logDebug()
		return nil, nil
	}
	factory, found := notifierFactories[cfg.Type]
	if !found {
		return nil, fmt.Errorf("未知告警类型 %q", cfg.Type)
	}
	if cfg.Token == "" {
		return nil, errors.New("告警 token 为空")
	}
	job := *b
	job.ctx, job.conf = ctx, cfg
	job.warnItems = append([]string(nil), b.warnItems...)
	return factory(&job), nil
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

var botClient = &http.Client{
	Timeout:       3 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func sendBot(ctx context.Context, endpoint string, payload map[string]any, checkResponse func([]byte) error) error {
	body, err := sonic.Marshal(payload)
	if err != nil {
		return fmt.Errorf("序列化告警: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return errors.New("创建告警请求失败")
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := botClient.Do(req)
	if err != nil {
		var requestErr *url.Error
		if errors.As(err, &requestErr) {
			err = requestErr.Err
		}
		return fmt.Errorf("发送告警: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("告警 HTTP 状态 %d", res.StatusCode)
	}
	const maxResponse = 64 * 1024
	body, err = io.ReadAll(io.LimitReader(res.Body, maxResponse+1))
	if err != nil {
		return fmt.Errorf("读取告警响应: %w", err)
	}
	if len(body) > maxResponse {
		return errors.New("告警响应超出大小限制")
	}
	return checkResponse(body)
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
