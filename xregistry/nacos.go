package xregistry

import (
	"fmt"
	"os"
	"sync"

	"github.com/l417325749/go-basic/xconf"
	"github.com/mitchellh/mapstructure"
	"github.com/nacos-group/nacos-sdk-go/v2/clients"
	"github.com/nacos-group/nacos-sdk-go/v2/clients/naming_client"
	"github.com/nacos-group/nacos-sdk-go/v2/common/constant"
	"github.com/nacos-group/nacos-sdk-go/v2/vo"
)

var (
	iClient naming_client.INamingClient
	once    sync.Once
)

type nacosConfig struct {
	Host        string `mapstructure:"host"`
	HttpPort    uint64 `mapstructure:"http_port"`
	GRPCPort    uint64 `mapstructure:"grpc_port"`
	NamespaceID string `mapstructure:"namespace_id"`
	LogDir      string `mapstructure:"log_dir"`
	CacheDir    string `mapstructure:"cache_dir"`
	LogLevel    string `mapstructure:"log_level"`
}

func GetNacosIClient() naming_client.INamingClient {
	once.Do(func() {
		cli, err := newNamingClient()
		if err != nil {
			fmt.Fprintf(os.Stderr, "nacos naming client: %v\n", err)
			return
		}
		iClient = cli
	})
	return iClient
}

func newNamingClient() (naming_client.INamingClient, error) {
	nacosMap := xconf.Get("nacos")
	if nacosMap == nil {
		return nil, fmt.Errorf("未找到 nacos 配置")
	}
	var nacosConf nacosConfig
	if err := mapstructure.Decode(nacosMap, &nacosConf); err != nil {
		return nil, fmt.Errorf("解析 nacos 配置: %w", err)
	}
	if nacosConf.Host == "" {
		return nil, fmt.Errorf("nacos host 为空")
	}

	sc := []constant.ServerConfig{
		*constant.NewServerConfig(nacosConf.Host, nacosConf.HttpPort, constant.WithGrpcPort(nacosConf.GRPCPort)),
	}
	cc := constant.ClientConfig{
		NamespaceId:         nacosConf.NamespaceID,
		TimeoutMs:           5000,
		NotLoadCacheAtStart: true,
		LogDir:              nacosConf.LogDir,
		CacheDir:            nacosConf.CacheDir,
		LogLevel:            nacosConf.LogLevel,
	}
	return clients.NewNamingClient(vo.NacosClientParam{
		ClientConfig:  &cc,
		ServerConfigs: sc,
	})
}
