package xredis

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/l417325749/go-basic/internal/defaults"
	"github.com/l417325749/go-basic/xconf"
	"github.com/mitchellh/mapstructure"
	"github.com/redis/go-redis/v9"
)

type redisConfig struct {
	Addr           string        `mapstructure:"addr"`
	Password       string        `mapstructure:"password"`
	DB             int           `mapstructure:"db"`
	MinIdleConns   int           `mapstructure:"min_idle_conns"`
	MaxIdleConns   int           `mapstructure:"max_idle_conns"`
	MaxActiveConns int           `mapstructure:"max_active_conns"`
	DialTimeout    time.Duration `mapstructure:"dial_timeout"`
	ReadTimeout    time.Duration `mapstructure:"read_timeout"`
	WriteTimeout   time.Duration `mapstructure:"write_timeout"`
	PoolTimeout    time.Duration `mapstructure:"pool_timeout"`
	LogEnabled     bool          `mapstructure:"log_enabled"`
	LogArgs        bool          `mapstructure:"log_args"`
}

var (
	instances = make(map[string]*redis.Client)
	mu        sync.RWMutex
	once      sync.Once
	initErr   error
)

func initRedisClient(ctx context.Context, group string, config redisConfig) (*redis.Client, error) {
	if config.Addr == "" {
		return nil, fmt.Errorf("redis 地址配置为 group %s 必填", group)
	}

	client := redis.NewClient(&redis.Options{
		Addr:                  config.Addr,
		Password:              config.Password,
		DB:                    config.DB,
		MinIdleConns:          config.MinIdleConns,
		MaxIdleConns:          config.MaxIdleConns,
		MaxActiveConns:        config.MaxActiveConns,
		DialTimeout:           orDefault(config.DialTimeout, 3*time.Second),
		ReadTimeout:           orDefault(config.ReadTimeout, 3*time.Second),
		WriteTimeout:          orDefault(config.WriteTimeout, 3*time.Second),
		PoolTimeout:           orDefault(config.PoolTimeout, 4*time.Second),
		ContextTimeoutEnabled: true,
	})

	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("无法连接到 Redis 实例 %s: %w", group, errors.Join(err, client.Close()))
	}
	if config.LogEnabled {
		client.AddHook(HookLog{LogArgs: config.LogArgs})
	}
	return client, nil
}

func Init() error {
	once.Do(func() {
		initErr = setup()
	})
	return initErr
}

func setup() error {
	loaded, err := Open(context.Background(), xconf.Get("redis"))
	mu.Lock()
	instances = loaded.instances
	mu.Unlock()
	return err
}

// Clients owns the Redis clients opened for one configuration.
type Clients struct {
	instances map[string]*redis.Client
	order     []string
	closeOnce sync.Once
	closeErr  error
}

func (c *Clients) Get(name string) (*redis.Client, bool) {
	client, ok := c.instances[name]
	return client, ok
}

func (c *Clients) Close() error {
	c.closeOnce.Do(func() {
		var errs []error
		for _, name := range slices.Backward(c.order) {
			if err := c.instances[name].Close(); err != nil {
				errs = append(errs, fmt.Errorf("redis %s: %w", name, err))
			}
		}
		c.closeErr = errors.Join(errs...)
	})
	return c.closeErr
}

// Open returns the successfully opened groups even if another group fails.
// The caller owns the returned clients on both success and failure.
func Open(ctx context.Context, raw any) (*Clients, error) {
	loaded := &Clients{instances: make(map[string]*redis.Client)}
	if raw == nil {
		return loaded, nil
	}
	var redisConfigs map[string]redisConfig
	decoder, err := mapstructure.NewDecoder(&mapstructure.DecoderConfig{
		Result: &redisConfigs, DecodeHook: mapstructure.StringToTimeDurationHookFunc(),
	})
	if err != nil {
		return loaded, err
	}
	if err := decoder.Decode(raw); err != nil {
		return loaded, fmt.Errorf("解析 redis 配置: %w", err)
	}

	var errs []error
	for _, rg := range slices.Sorted(maps.Keys(redisConfigs)) {
		if err := ctx.Err(); err != nil {
			errs = append(errs, err)
			break
		}
		client, err := initRedisClient(ctx, rg, redisConfigs[rg])
		if err != nil {
			errs = append(errs, err)
			continue
		}
		loaded.instances[rg] = client
		loaded.order = append(loaded.order, rg)
	}
	return loaded, errors.Join(errs...)
}

func GetDefaultInstance() *redis.Client {
	return GetInstance("default")
}

func GetInstance(name string) *redis.Client {
	db, exists := getInstance(name)
	if !exists {
		panic(fmt.Sprintf("redis 实例 %s 不存在", name))
	}
	return db
}

func HasInstance(name string) bool {
	_, exists := getInstance(name)
	return exists
}

func getInstance(name string) (*redis.Client, bool) {
	if clients, ok := defaults.Get[*Clients]("redis"); ok {
		return clients.Get(name)
	}
	mu.RLock()
	defer mu.RUnlock()
	client, exists := instances[name]
	return client, exists
}

func orDefault(d, fallback time.Duration) time.Duration {
	if d > 0 {
		return d
	}
	return fallback
}
