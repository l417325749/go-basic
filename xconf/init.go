package xconf

import (
	"errors"
	"fmt"
	"sync"

	"github.com/nacos-group/nacos-sdk-go/v2/clients"
	"github.com/nacos-group/nacos-sdk-go/v2/clients/config_client"
	"github.com/nacos-group/nacos-sdk-go/v2/common/constant"
	"github.com/nacos-group/nacos-sdk-go/v2/vo"
	"github.com/spf13/viper"
	"gopkg.in/yaml.v3"
)

type Config struct {
	viper *viper.Viper  // 底层viper实例
	lock  *sync.RWMutex // 并发控制锁
}

var (
	instance *Config // 单例实例
)

func init() {
	instance = &Config{
		viper: viper.New(),
		lock:  &sync.RWMutex{},
	}

	// 初始化文件配置
	instance.initFileConfig()

	// 初始化Nacos配置
	_, err := instance.initNacosConfig()
	if err != nil {
		fmt.Println(err.Error())
	}
}

func GetViper() *viper.Viper {
	return instance.viper
}

// initFileConfig 初始化文件配置
func (c *Config) initFileConfig() {
	c.viper.AddConfigPath("xconf")  // 配置文件所在路径
	c.viper.SetConfigName("config") // 配置文件名
	c.viper.SetConfigType("yaml")   // 配置文件类型

	if err := c.viper.ReadInConfig(); err != nil {
		var configFileNotFoundError viper.ConfigFileNotFoundError
		if errors.As(err, &configFileNotFoundError) {
			panic("未找到配置文件")
		}
	}

	c.viper.WatchConfig()
}

// initNacosConfig 初始化 Nacos 配置
func (c *Config) initNacosConfig() (config_client.IConfigClient, error) {
	// 配置 Nacos 客户端
	serverConfigs := []constant.ServerConfig{
		{
			IpAddr:   c.viper.GetString("nacos.host"),
			GrpcPort: c.viper.GetUint64("nacos.grpc_port"),
		},
	}
	clientConfig := constant.ClientConfig{
		NamespaceId:         c.viper.GetString("nacos.namespace_id"),
		TimeoutMs:           5000,
		NotLoadCacheAtStart: true,
		LogDir:              "./nacos/log",
		CacheDir:            "./nacos/cache",
		LogLevel:            "debug",
	}

	// 创建 Nacos 配置客户端
	client, err := clients.NewConfigClient(
		vo.NacosClientParam{
			ClientConfig:  &clientConfig,
			ServerConfigs: serverConfigs,
		},
	)
	if err != nil {
		return nil, err
	}

	// 将 Nacos 配置加载到 Viper
	// 遍历配置项，获取并监听每个配置
	for _, config := range c.viper.Get("nacos.configs").([]any) {
		// 从 Nacos 获取配置
		configMap, ok := config.(map[string]any)
		if !ok {
			fmt.Println("configs 配置项不是有效的 map")
			continue
		}

		dataKey, _ := configMap["data_key"].(string)
		dataID, _ := configMap["data_id"].(string)
		group, _ := configMap["group"].(string)

		content, err := client.GetConfig(vo.ConfigParam{
			DataId: dataID,
			Group:  group,
		})
		if err != nil {
			return nil, err
		}

		// 将 Nacos 配置加载到 Viper
		var cMap map[string]interface{}
		if err = yaml.Unmarshal([]byte(content), &cMap); err != nil {
			panic(fmt.Sprintf("将 YAML 字符串转换为 map 失败: %v\n", err))
		}

		if err = c.viper.MergeConfigMap(map[string]interface{}{
			dataKey: cMap,
		}); err != nil {
			return nil, err
		}

		// 监听 Nacos 配置变更
		if err = client.ListenConfig(vo.ConfigParam{
			DataId: dataID,
			Group:  group,
			OnChange: func(namespace, group, dataId, data string) {
				c.lock.Lock()
				defer c.lock.Unlock()
				//fmt.Printf("Nacos 配置变更: namespace=%s, group=%s, dataId=%s, data=%s\n", namespace, group, dataId, data)
				// 重新加载配置
				if err := c.viper.MergeConfigMap(map[string]interface{}{
					dataKey: data,
				}); err != nil {
					fmt.Printf("合并 Nacos 配置变更出错: %v\n", err)
				}
			},
		}); err != nil {
			return nil, err
		}
	}

	return client, nil
}
