package xbootstrap

import (
	"github.com/l417325749/go-basic/xconf"
	"github.com/l417325749/go-basic/xhttp"
	"github.com/l417325749/go-basic/xlog"
	"github.com/l417325749/go-basic/xmysql"
	"github.com/l417325749/go-basic/xredis"
)

func KitexInit() {
	xconf.Init()
	xlog.Init()
	xmysql.Init()
	xredis.Init()
	xhttp.InitDefaultHertzClient()
}
