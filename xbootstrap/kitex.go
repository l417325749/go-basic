package xbootstrap

import (
	"fmt"

	"github.com/l417325749/go-basic/xconf"
	"github.com/l417325749/go-basic/xhttp"
	"github.com/l417325749/go-basic/xlog"
	"github.com/l417325749/go-basic/xmysql"
	"github.com/l417325749/go-basic/xredis"
)

func KitexInit() error {
	if err := xconf.Init(); err != nil {
		return fmt.Errorf("init config: %w", err)
	}
	if err := xlog.Init(); err != nil {
		return fmt.Errorf("init log: %w", err)
	}
	if err := xmysql.Init(); err != nil {
		return fmt.Errorf("init mysql: %w", err)
	}
	if err := xredis.Init(); err != nil {
		return fmt.Errorf("init redis: %w", err)
	}
	if err := xhttp.InitDefaultHertzClient(); err != nil {
		return fmt.Errorf("init hertz: %w", err)
	}
	return nil
}
