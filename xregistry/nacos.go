package xregistry

import (
	"github.com/l417325749/go-basic/xconf"
	"github.com/mitchellh/mapstructure"
	"github.com/nacos-group/nacos-sdk-go/v2/clients"
	"github.com/nacos-group/nacos-sdk-go/v2/clients/naming_client"
	"github.com/nacos-group/nacos-sdk-go/v2/common/constant"
	"github.com/nacos-group/nacos-sdk-go/v2/vo"
	"sync"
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
		nacosMap := xconf.Get("nacos")
		if nacosMap == nil {
			return
		}

		var nacosConf nacosConfig
		_ = mapstructure.Decode(nacosMap, &nacosConf)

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

		cli, err := clients.NewNamingClient(
			vo.NacosClientParam{
				ClientConfig:  &cc,
				ServerConfigs: sc,
			},
		)
		if err != nil {
			panic(err)
		}

		iClient = cli
	})

	return iClient
}
