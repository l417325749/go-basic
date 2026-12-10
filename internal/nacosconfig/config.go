package nacosconfig

import (
	"github.com/nacos-group/nacos-sdk-go/v2/common/constant"
	"github.com/nacos-group/nacos-sdk-go/v2/vo"
)

type Connection struct {
	Host        string `mapstructure:"host"`
	HTTPPort    uint64 `mapstructure:"http_port"`
	GRPCPort    uint64 `mapstructure:"grpc_port"`
	NamespaceID string `mapstructure:"namespace_id"`
	LogDir      string `mapstructure:"log_dir"`
	CacheDir    string `mapstructure:"cache_dir"`
	LogLevel    string `mapstructure:"log_level"`
}

func (c Connection) ClientParam() vo.NacosClientParam {
	port := c.HTTPPort
	if port == 0 {
		port = 8848
	}
	return vo.NacosClientParam{
		ServerConfigs: []constant.ServerConfig{
			*constant.NewServerConfig(c.Host, port, constant.WithGrpcPort(c.GRPCPort)),
		},
		ClientConfig: &constant.ClientConfig{
			NamespaceId:         c.NamespaceID,
			TimeoutMs:           5000,
			NotLoadCacheAtStart: true,
			LogDir:              c.LogDir,
			CacheDir:            c.CacheDir,
			LogLevel:            c.LogLevel,
		},
	}
}
