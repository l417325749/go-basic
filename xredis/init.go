package xredis

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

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
}

var (
	instances = make(map[string]*redis.Client)
	mu        sync.RWMutex
	once      sync.Once
	initErr   error
)

func initRedisClient(group string, config redisConfig) (*redis.Client, error) {
	if config.Addr == "" {
		return nil, fmt.Errorf("redis 地址配置为 group %s 必填", group)
	}

	client := redis.NewClient(&redis.Options{
		Addr:           config.Addr,
		Password:       config.Password,
		DB:             config.DB,
		MinIdleConns:   config.MinIdleConns,
		MaxIdleConns:   config.MaxIdleConns,
		MaxActiveConns: config.MaxActiveConns,
		DialTimeout:    orDefault(config.DialTimeout, 3*time.Second),
		ReadTimeout:    orDefault(config.ReadTimeout, 3*time.Second),
		WriteTimeout:   orDefault(config.WriteTimeout, 3*time.Second),
		PoolTimeout:    orDefault(config.PoolTimeout, 4*time.Second),
	})

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("无法连接到 Redis 实例 %s: %w", group, err)
	}
	if config.LogEnabled {
		client.AddHook(HookLog{})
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
	raw := xconf.Get("redis")
	if raw == nil {
		return nil
	}
	var redisConfigs map[string]redisConfig
	if err := mapstructure.Decode(raw, &redisConfigs); err != nil {
		return fmt.Errorf("解析 redis 配置: %w", err)
	}

	var errs []error
	loaded := make(map[string]*redis.Client, len(redisConfigs))
	for rg, rc := range redisConfigs {
		client, err := initRedisClient(rg, rc)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		loaded[rg] = client
	}
	mu.Lock()
	instances = loaded
	mu.Unlock()
	return errors.Join(errs...)
}

func GetDefaultInstance() *redis.Client {
	return GetInstance("default")
}

func GetInstance(name string) *redis.Client {
	mu.RLock()
	defer mu.RUnlock()
	db, exists := instances[name]
	if !exists {
		panic(fmt.Sprintf("redis 实例 %s 不存在", name))
	}
	return db
}

func HasInstance(name string) bool {
	mu.RLock()
	defer mu.RUnlock()
	_, exists := instances[name]
	return exists
}

func orDefault(d, fallback time.Duration) time.Duration {
	if d > 0 {
		return d
	}
	return fallback
}
