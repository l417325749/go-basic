package xconf

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"sync"

	"github.com/l417325749/go-basic/internal/defaults"
	"github.com/l417325749/go-basic/internal/nacosconfig"
	"github.com/nacos-group/nacos-sdk-go/v2/clients"
	"github.com/nacos-group/nacos-sdk-go/v2/clients/config_client"
	"github.com/nacos-group/nacos-sdk-go/v2/vo"
	"github.com/spf13/viper"
	"gopkg.in/yaml.v3"
)

var (
	once    sync.Once
	initErr error
	local   Store
)

// Store holds configuration and owns its remote listener.
type Store struct {
	values    sync.Map
	client    config_client.IConfigClient
	listeners []vo.ConfigParam
	closeOnce sync.Once
	closeErr  error
}

type nacosConfig struct {
	nacosconfig.Connection `mapstructure:",squash"`
	Configs                []struct {
		DataKey string `mapstructure:"data_key"`
		DataID  string `mapstructure:"data_id"`
		Group   string `mapstructure:"group"`
	} `mapstructure:"configs"`
}

func Get(key string) any {
	if store, ok := defaults.Get[*Store]("config"); ok {
		return store.Get(key)
	}
	return local.Get(key)
}

func (s *Store) Get(key string) any {
	value, ok := s.values.Load(key)
	if !ok || value == nil {
		return nil
	}
	return clone(reflect.ValueOf(value)).Interface()
}

func clone(v reflect.Value) reflect.Value {
	switch v.Kind() {
	case reflect.Interface:
		if !v.IsNil() {
			return clone(v.Elem())
		}
	case reflect.Map:
		if !v.IsNil() {
			copy := reflect.MakeMapWithSize(v.Type(), v.Len())
			for iter := v.MapRange(); iter.Next(); {
				copy.SetMapIndex(iter.Key(), clone(iter.Value()))
			}
			return copy
		}
	case reflect.Slice:
		if !v.IsNil() {
			copy := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
			for i := range v.Len() {
				copy.Index(i).Set(clone(v.Index(i)))
			}
			return copy
		}
	}
	return v
}

func Init() error {
	once.Do(func() {
		initErr = local.load(context.Background())
		if initErr != nil {
			initErr = errors.Join(initErr, local.Close())
		}
	})
	return initErr
}

// Open loads an independent configuration store.
func Open(ctx context.Context) (*Store, error) {
	s := &Store{}
	if err := s.load(ctx); err != nil {
		return nil, errors.Join(err, s.Close())
	}
	return s, nil
}

func (s *Store) Close() error {
	s.closeOnce.Do(func() {
		if s.client != nil {
			var errs []error
			for _, listener := range s.listeners {
				if err := s.client.CancelListenConfig(listener); err != nil {
					errs = append(errs, fmt.Errorf("cancel Nacos listener %s: %w", listener.DataId, err))
				}
			}
			s.client.CloseClient()
			s.closeErr = errors.Join(errs...)
		}
	})
	return s.closeErr
}

func (s *Store) load(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	viperInstance := viper.New()
	viperInstance.AddConfigPath("conf")
	viperInstance.SetConfigName("conf")
	viperInstance.SetConfigType("yaml")

	if err := viperInstance.ReadInConfig(); err != nil {
		return fmt.Errorf("读取配置文件: %w", err)
	}
	for k, v := range viperInstance.AllSettings() {
		s.values.Store(k, v)
	}
	return s.initNacosConfig(ctx, viperInstance.Sub("nacos"))
}

func (s *Store) initNacosConfig(ctx context.Context, sub *viper.Viper) error {
	if sub == nil {
		return nil
	}
	cfg := &nacosConfig{}
	if err := sub.Unmarshal(cfg); err != nil {
		return fmt.Errorf("解析 nacos 配置: %w", err)
	}
	if cfg.Host == "" || len(cfg.Configs) == 0 {
		return nil
	}
	client, err := clients.NewConfigClient(cfg.ClientParam())
	if err != nil {
		return err
	}
	s.client = client

	for _, c := range cfg.Configs {
		if err := ctx.Err(); err != nil {
			return err
		}
		dataKey, dataID, group := c.DataKey, c.DataID, c.Group
		content, err := client.GetConfig(vo.ConfigParam{
			DataId: dataID,
			Group:  group,
		})
		if err != nil {
			return fmt.Errorf("拉取 nacos 配置 %s: %w", dataID, err)
		}
		if err = s.storeYAML(dataKey, content); err != nil {
			return fmt.Errorf("解析 nacos 配置 %s: %w", dataID, err)
		}
		listener := vo.ConfigParam{
			DataId: dataID,
			Group:  group,
			OnChange: func(_, _, dataId, data string) {
				if err := s.storeYAML(dataKey, data); err != nil {
					fmt.Fprintf(os.Stderr, "nacos 配置解析失败 dataId=%s: %v\n", dataId, err)
				}
			},
		}
		if err = client.ListenConfig(listener); err != nil {
			return fmt.Errorf("监听 nacos 配置 %s: %w", dataID, err)
		}
		s.listeners = append(s.listeners, vo.ConfigParam{DataId: dataID, Group: group})
	}
	return ctx.Err()
}

// storeYAML 每次解析到新 map 再替换，避免旧字段残留，也避免和读取方并发改同一张 map。
func (s *Store) storeYAML(key, data string) error {
	var parsed map[string]any
	if err := yaml.Unmarshal([]byte(data), &parsed); err != nil {
		return err
	}
	if parsed == nil {
		parsed = map[string]any{}
	}
	s.values.Store(key, parsed)
	return nil
}
