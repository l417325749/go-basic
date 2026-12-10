package xalarm

import "context"

type notifier interface {
	send(context.Context) error
}

var notifierFactories = map[string]func(*baseBuilder) notifier{
	"feishu": newFeishu,
	"ding":   newDing,
}
