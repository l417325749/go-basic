package xalarm

type notifier interface {
	SendDo()
}

var notifierFactories = map[string]func(*baseBuilder) notifier{
	"feishu": newFeishu,
	"ding":   newDing,
}
