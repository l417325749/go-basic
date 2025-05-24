package xredis

import (
	"fmt"

	"github.com/l417325749/go-basic/xconf"
	"github.com/redis/go-redis/v9"
)

var (
	instances map[string]*redis.Client
)

func init() {
	instances = make(map[string]*redis.Client)
	// 获取多个redis实例
	cf := xconf.GetViper().Get("redis")
	redisConfigs, ok := cf.(map[string]any)
	if !ok {
		fmt.Println("redis 配置项不是有效的 map")
		return
	}

	for group, redisConfig := range redisConfigs {
		redisMap, _ := redisConfig.(map[string]any)

		client := redis.NewClient(
			&redis.Options{
				Addr:           redisMap["addr"].(string),          // 主机名+冒号+端口，默认localhost:6379
				Password:       redisMap["password"].(string),      // 密码
				DB:             redisMap["db"].(int),               // DB
				MinIdleConns:   redisMap["min_idle_conns"].(int),   // 最小空闲连接数
				MaxIdleConns:   redisMap["max_idle_conns"].(int),   // 最大空闲连接数
				MaxActiveConns: redisMap["max_active_conns"].(int), // 连接池最大连接数
			})

		if redisMap["log_enabled"].(bool) {
			client.AddHook(HookLog{})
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
		panic(fmt.Sprintf("redis instance %s not found", name))
	}
	return db
}

// HasInstance 检查是否存在指定名称的redis实例
func HasInstance(name string) bool {
	_, exists := instances[name]
	return exists
}
