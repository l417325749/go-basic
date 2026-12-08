package xconf

import (
	"fmt"
	"os"
	"sync"

	"github.com/nacos-group/nacos-sdk-go/v2/clients"
	"github.com/nacos-group/nacos-sdk-go/v2/clients/config_client"
	"github.com/nacos-group/nacos-sdk-go/v2/common/constant"
	"github.com/nacos-group/nacos-sdk-go/v2/vo"
	"github.com/spf13/viper"
	"gopkg.in/yaml.v3"
)

var (
	viperInstance *viper.Viper
	once          sync.Once
	initErr       error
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

func Init() error {
	once.Do(func() {
		initErr = setup()
	})
	return initErr
}

func setup() error {
	viperInstance = viper.New()
	if err := initFileConfig(); err != nil {
		return err
	}
	if _, err := initNacosConfig(); err != nil {
		return err
	}
	return nil
}

func initFileConfig() error {
	viperInstance.AddConfigPath("conf")
	viperInstance.SetConfigName("conf")
	viperInstance.SetConfigType("yaml")

	if err := viperInstance.ReadInConfig(); err != nil {
		return fmt.Errorf("读取配置文件: %w", err)
	}
	for k, v := range viperInstance.AllSettings() {
		syncMap.Store(k, v)
	}
	return nil
}

func initNacosConfig() (config_client.IConfigClient, error) {
	sub := viperInstance.Sub("nacos")
	if sub == nil {
		return nil, nil
	}
	cfg := &nacosConfig{}
	if err := sub.Unmarshal(cfg); err != nil {
		return nil, fmt.Errorf("解析 nacos 配置: %w", err)
	}
	if cfg.Host == "" {
		return nil, nil
	}
	nacosConf = cfg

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
	client, err := clients.NewConfigClient(vo.NacosClientParam{
		ClientConfig:  &clientConfig,
		ServerConfigs: serverConfigs,
	})
	if err != nil {
		return nil, err
	}

	for _, c := range nacosConf.Configs {
		dataKey, dataID, group := c.DataKey, c.DataID, c.Group
		content, err := client.GetConfig(vo.ConfigParam{
			DataId: dataID,
			Group:  group,
		})
		if err != nil {
			return nil, fmt.Errorf("拉取 nacos 配置 %s: %w", dataID, err)
		}
		if err = storeYAML(dataKey, content); err != nil {
			return nil, fmt.Errorf("解析 nacos 配置 %s: %w", dataID, err)
		}
		if err = client.ListenConfig(vo.ConfigParam{
			DataId: dataID,
			Group:  group,
			OnChange: func(_, _, dataId, data string) {
				if err := storeYAML(dataKey, data); err != nil {
					fmt.Fprintf(os.Stderr, "nacos 配置解析失败 dataId=%s: %v\n", dataId, err)
				}
			},
		}); err != nil {
			return nil, fmt.Errorf("监听 nacos 配置 %s: %w", dataID, err)
		}
	}
	return client, nil
}

// storeYAML 每次解析到新 map 再替换，避免旧字段残留，也避免和读取方并发改同一张 map。
func storeYAML(key, data string) error {
	var parsed map[string]any
	if err := yaml.Unmarshal([]byte(data), &parsed); err != nil {
		return err
	}
	if parsed == nil {
		parsed = map[string]any{}
	}
	syncMap.Store(key, parsed)
	return nil
}
