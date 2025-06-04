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

var (
	viperInstance *viper.Viper // 单例实例
	once          sync.Once
	syncMap       sync.Map
	nacosConf     *nacosConfig
)

type nacosConfig struct {
	Host        string `mapstructure:"host"`
	GRPCPort    uint64 `mapstructure:"grpc_port"`
	NamespaceID string `mapstructure:"namespace_id"`
	LogDir      string `mapstructure:"log_dir"`
	CacheDir    string `mapstructure:"cache_dir"`
	LogLevel    string `mapstructure:"log_level"`
	Configs     []struct {
		DataKey string `mapstructure:"data_key"`
		DataID  string `mapstructure:"data_id"`
		Group   string `mapstructure:"group"`
	} `mapstructure:"configs"`
}

func Get(key string) any {
	value, _ := syncMap.Load(key)
	return value
}

func Init() {
	once.Do(func() {
		viperInstance = viper.New()

		// 初始化文件配置
		initFileConfig()

		// 初始化Nacos配置
		_, err := initNacosConfig()
		if err != nil {
			fmt.Println(err.Error())
		}
	})
}

// initFileConfig 初始化文件配置
func initFileConfig() {
	viperInstance.AddConfigPath("xconf") // 配置文件所在路径
	//viperInstance.AddConfigPath("conf")   // 配置文件所在路径
	viperInstance.SetConfigName("config") // 配置文件名
	viperInstance.SetConfigType("yaml")   // 配置文件类型

	if err := viperInstance.ReadInConfig(); err != nil {
		var configFileNotFoundError viper.ConfigFileNotFoundError
		if errors.As(err, &configFileNotFoundError) {
			panic("未找到配置文件")
		}
	}

	for k, v := range viperInstance.AllSettings() {
		syncMap.Store(k, v)
	}
}

// initNacosConfig 初始化 Nacos 配置
func initNacosConfig() (config_client.IConfigClient, error) {
	_ = viperInstance.Sub("nacos").Unmarshal(&nacosConf)

	// 配置 Nacos 客户端
	serverConfigs := []constant.ServerConfig{
		{
			IpAddr:   nacosConf.Host,
			GrpcPort: nacosConf.GRPCPort,
		},
	}
	clientConfig := constant.ClientConfig{
		NamespaceId:         nacosConf.NamespaceID,
		TimeoutMs:           5000,
		NotLoadCacheAtStart: true,
		LogDir:              nacosConf.LogDir,
		CacheDir:            nacosConf.CacheDir,
		LogLevel:            nacosConf.LogLevel,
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
	for _, c := range nacosConf.Configs {
		content, err := client.GetConfig(vo.ConfigParam{
			DataId: c.DataID,
			Group:  c.Group,
		})
		if err != nil {
			return nil, err
		}

		// 将 Nacos 配置加载到 Viper
		var cMap map[string]any
		if err = yaml.Unmarshal([]byte(content), &cMap); err != nil {
			panic(fmt.Sprintf("将 YAML 字符串转换为 map 失败: %v\n", err))
		}

		syncMap.Store(c.DataKey, cMap)

		// 监听 Nacos 配置变更
		_ = client.ListenConfig(vo.ConfigParam{
			DataId: c.DataID,
			Group:  c.Group,
			OnChange: func(namespace, group, dataId, data string) {
				//fmt.Printf("Nacos 配置变更: namespace=%s, group=%s, dataId=%s, data=%s\n", namespace, group, dataId, data)

				if err = yaml.Unmarshal([]byte(data), &cMap); err != nil {
					panic(fmt.Sprintf("将 YAML 字符串转换为 map 失败: %v\n", err))
				}

				syncMap.Store(c.DataKey, cMap)
			},
		})
	}

	return client, nil
}
