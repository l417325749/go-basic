package xregistry

import (
	"fmt"
	"os"
	"sync"

	"github.com/l417325749/go-basic/internal/nacosconfig"
	"github.com/l417325749/go-basic/xconf"
	"github.com/mitchellh/mapstructure"
	"github.com/nacos-group/nacos-sdk-go/v2/clients"
	"github.com/nacos-group/nacos-sdk-go/v2/clients/naming_client"
)

var (
	iClient naming_client.INamingClient
	mu      sync.Mutex
)

func GetNacosIClient() naming_client.INamingClient {
	cli, err := GetNamingClient()
	if err != nil {
		fmt.Fprintf(os.Stderr, "nacos naming client: %v\n", err)
	}
	return cli
}

// GetNamingClient creates and caches the default Naming client on success.
func GetNamingClient() (naming_client.INamingClient, error) {
	mu.Lock()
	defer mu.Unlock()
	if iClient == nil {
		cli, err := Open(xconf.Get("nacos"))
		if err != nil {
			return nil, err
		}
		iClient = cli
	}
	return iClient, nil
}

// Close releases the cached Naming client.
func Close() {
	mu.Lock()
	defer mu.Unlock()
	if iClient != nil {
		iClient.CloseClient()
		iClient = nil
	}
}

// Open creates a Naming client owned by the caller.
func Open(nacosMap any) (naming_client.INamingClient, error) {
	if nacosMap == nil {
		return nil, fmt.Errorf("未找到 nacos 配置")
	}
	var nacosConf nacosconfig.Connection
	if err := mapstructure.Decode(nacosMap, &nacosConf); err != nil {
		return nil, fmt.Errorf("解析 nacos 配置: %w", err)
	}
	if nacosConf.Host == "" {
		return nil, fmt.Errorf("nacos host 为空")
	}

	return clients.NewNamingClient(nacosConf.ClientParam())
}
