package xalarm

import (
	"context"
	"fmt"
	"strings"

	"github.com/bytedance/sonic"
	"github.com/l417325749/go-basic/xconf"
)

// config 单个配置
type config struct {
	Enabled bool   `json:"enabled"`
	Token   string `json:"token"`
	Type    string `json:"type"`
	Secret  string `json:"secret"`
}

// baseBuilder 基类
type baseBuilder struct {
	ctx               context.Context
	group             string
	title             string
	template          string
	warnItemsOriginal []any
	warnItems         []string
	conf              config
}

func New() *baseBuilder {
	b := &baseBuilder{
		ctx:      context.TODO(), // 默认context
		group:    "default",      // 默认组
		template: "red",          // 默认红色模板
	}

	return b
}

// SetTitle 设置标题
func (b *baseBuilder) SetTitle(title string) *baseBuilder {
	b.title = title
	return b
}

// AppendItem 预警内容
func (b *baseBuilder) AppendItem(message map[string]any, title string) *baseBuilder {
	b.warnItemsOriginal = append(b.warnItemsOriginal, title, message) // 原始格式
	b.warnItems = append(b.warnItems, combiningItem(message, title))  // 转换为markdown格式
	return b
}

func (b *baseBuilder) logDebug() {
	fmt.Println("----------------------alarmMarkdown start---------------------")
	fmt.Println("Title:", b.title)
	fmt.Println("Warn Items:", b.warnItems)
	fmt.Println("----------------------alarmMarkdown end-----------------------")
}

func (b *baseBuilder) Send() {
	alarm := xconf.GetViper().Sub("alarm." + b.group) // 获取子配置
	// 检查子配置是否存在（避免 nil Viper 实例）
	if alarm == nil {
		b.logDebug()
		return
	}

	if err := alarm.Unmarshal(&b.conf); err != nil {
		b.logDebug()
		return
	}

	if factory, ok := notifierFactories[b.conf.Type]; ok {
		factory(b).SendDo()
	}
}

// SetCtx 设置context
func (b *baseBuilder) SetCtx(ctx context.Context) *baseBuilder {
	b.ctx = ctx
	return b
}

// SetGroup 设置组名
func (b *baseBuilder) SetGroup(group string) *baseBuilder {
	b.group = group
	return b
}

// SetTemplateRed 标题红色
func (b *baseBuilder) SetTemplateRed() *baseBuilder {
	b.template = "red"
	return b
}

// SetTemplateOrange 标题橙色
func (b *baseBuilder) SetTemplateOrange() *baseBuilder {
	b.template = "orange"
	return b
}

// SetTemplateGreen 标题绿色
func (b *baseBuilder) SetTemplateGreen() *baseBuilder {
	b.template = "green"
	return b
}

// combiningItem 函数用于将消息数组组合成格式化的字符串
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
			// 如果是数组或映射，将其转换为 JSON 字符串
			jsonData, err := sonic.Marshal(v)
			if err != nil {
				m1Str = fmt.Sprintf("Error encoding JSON: %v", err)
			} else {
				m1Str = string(jsonData)
			}
		default:
			// 其他类型直接转换为字符串
			m1Str = fmt.Sprintf("%v", v)
		}
		builder.WriteString("\n- ")
		builder.WriteString(k1)
		builder.WriteString(": ")
		builder.WriteString(m1Str)
	}
	return builder.String()
}
