package xbootstrap

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/l417325749/go-basic/internal/defaults"
	"github.com/l417325749/go-basic/xconf"
	"github.com/l417325749/go-basic/xhttp"
	"github.com/l417325749/go-basic/xlog"
	"github.com/l417325749/go-basic/xmysql"
	"github.com/l417325749/go-basic/xredis"
)

// Runtime owns the resources for one successful Start.
type Runtime struct {
	Config    *xconf.Store
	Log       *xlog.Output
	MySQL     *xmysql.Pools
	Redis     *xredis.Clients
	Hertz     *xhttp.HertzClients
	cleanup   []func() error
	closeOnce sync.Once
	closeErr  error
}

type startupStep struct {
	name string
	open func() (func() error, error)
}

// Start builds an independent runtime. The context controls startup.
func Start(ctx context.Context) (*Runtime, error) {
	r := &Runtime{}
	steps := []startupStep{
		{"config", func() (func() error, error) {
			var err error
			r.Config, err = xconf.Open(ctx)
			if err != nil {
				return nil, err
			}
			return r.Config.Close, nil
		}},
		{"log", func() (func() error, error) {
			var err error
			r.Log, err = xlog.Open(ctx, r.Config.Get("logger"), r.Config.Get("redis"))
			if r.Log == nil {
				return nil, err
			}
			return r.Log.Close, err
		}},
		{"mysql", func() (func() error, error) {
			var err error
			r.MySQL, err = xmysql.Open(ctx, r.Config.Get("mysql"))
			return r.MySQL.Close, err
		}},
		{"redis", func() (func() error, error) {
			var err error
			r.Redis, err = xredis.Open(ctx, r.Config.Get("redis"))
			return r.Redis.Close, err
		}},
		{"hertz", func() (func() error, error) {
			var err error
			r.Hertz, err = xhttp.OpenHertz(r.Config.Get)
			if err != nil {
				return nil, err
			}
			return r.Hertz.Close, nil
		}},
	}
	if err := r.start(ctx, steps); err != nil {
		return nil, errors.Join(err, r.Close())
	}
	return r, nil
}

func (r *Runtime) start(ctx context.Context, steps []startupStep) error {
	for _, step := range steps {
		if err := ctx.Err(); err != nil {
			return err
		}
		close, err := step.open()
		if close != nil {
			name := step.name
			r.cleanup = append(r.cleanup, func() error {
				if err := close(); err != nil {
					return fmt.Errorf("close %s: %w", name, err)
				}
				return nil
			})
		}
		if err != nil {
			return fmt.Errorf("init %s: %w", step.name, err)
		}
	}
	return ctx.Err()
}

// Close releases owned resources in reverse startup order.
func (r *Runtime) Close() error {
	r.closeOnce.Do(func() {
		var errs []error
		for _, close := range slices.Backward(r.cleanup) {
			if err := close(); err != nil {
				errs = append(errs, err)
			}
		}
		r.closeErr = errors.Join(errs...)
	})
	return r.closeErr
}

var kitex struct {
	sync.Mutex
	runtime *Runtime
	restore func()
}

// KitexInit installs the process defaults. Call it before starting service traffic.
func KitexInit() error {
	kitex.Lock()
	defer kitex.Unlock()
	if kitex.runtime != nil {
		return nil
	}
	r, err := Start(context.Background())
	if err != nil {
		return err
	}
	restoreLog := r.Log.InstallHertz()
	restoreHTTP := r.Hertz.Install()
	kitex.runtime = r
	kitex.restore = func() {
		restoreHTTP()
		restoreLog()
	}
	defaults.Publish(&defaults.Resources{
		"config": r.Config,
		"logger": r.Log,
		"mysql":  r.MySQL,
		"redis":  r.Redis,
	})
	return nil
}

// KitexClose releases the default runtime after service traffic has drained.
func KitexClose() error {
	kitex.Lock()
	defer kitex.Unlock()
	if kitex.runtime == nil {
		return nil
	}
	defaults.Publish(nil)
	kitex.restore()
	err := kitex.runtime.Close()
	kitex.runtime, kitex.restore = nil, nil
	return err
}
