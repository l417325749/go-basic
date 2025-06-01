package xredis

import (
	"context"
	"fmt"

	"github.com/l417325749/go-basic/xconf"
	"github.com/redis/go-redis/v9"
)

// RedisConfig Redis配置结构
type RedisConfig struct {
	Addr           string `mapstructure:"addr"`
	Password       string `mapstructure:"password"`
	DB             int    `mapstructure:"db"`
	MinIdleConns   int    `mapstructure:"min_idle_conns"`
	MaxIdleConns   int    `mapstructure:"max_idle_conns"`
	MaxActiveConns int    `mapstructure:"max_active_conns"`
	LogEnabled     bool   `mapstructure:"log_enabled"`
}

var (
	// instances 存储所有Redis实例的映射
	instances = make(map[string]*redis.Client)
)

// initRedisClient 初始化单个Redis客户端实例
func initRedisClient(group string, config RedisConfig) (*redis.Client, error) {
	if config.Addr == "" {
		return nil, fmt.Errorf("redis 地址配置为 group %s 必填", group)
	}

	client := redis.NewClient(
		&redis.Options{
			Addr:           config.Addr,
			Password:       config.Password,
			DB:             config.DB,
			MinIdleConns:   config.MinIdleConns,
			MaxIdleConns:   config.MaxIdleConns,
			MaxActiveConns: config.MaxActiveConns,
		})

	// 检查Redis连接
	_, err := client.Ping(context.TODO()).Result()
	if err != nil {
		return nil, fmt.Errorf("无法连接到Redis实例 %s: %v", group, err)
	}

	if config.LogEnabled {
		client.AddHook(HookLog{})
	}

	return client, nil
}

func init() {
	// 获取多个redis实例
	cf := xconf.GetViper().Get("redis")
	if cf == nil {
		fmt.Println("警告: 配置文件中未找到 'redis' 配置项")
		return
	}

	redisConfigs, ok := cf.(map[string]any)
	if !ok {
		fmt.Println("警告: redis 配置项不是有效的 map 结构")
		return
	}

	for group := range redisConfigs {
		var config RedisConfig
		// 使用 viper UnmarshalKey 解析配置到 RedisConfig 结构体
		if err := xconf.GetViper().UnmarshalKey(fmt.Sprintf("redis.%s", group), &config); err != nil {
			fmt.Printf("警告: 解析 Redis 组 %s 配置失败: %v\n", group, err)
			continue
		}

		// 初始化 Redis 客户端
		client, err := initRedisClient(group, config)
		if err != nil {
			fmt.Printf("初始化 Redis 组 %s 失败: %v\n", group, err)
			continue
		}

		instances[group] = client
	}
}

func GetDefaultInstance() *redis.Client {
	return GetInstance("default")
}

// GetInstance 根据名称获取redis实例
func GetInstance(name string) *redis.Client {
	db, exists := instances[name]
	if !exists {
		panic(fmt.Sprintf("redis 实例 %s 不存在", name))
	}
	return db
}

// HasInstance 检查是否存在指定名称的redis实例
func HasInstance(name string) bool {
	_, exists := instances[name]
	return exists
}
