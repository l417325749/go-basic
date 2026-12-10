package xmysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"

	mysqlDriver "github.com/go-sql-driver/mysql"
	"github.com/l417325749/go-basic/internal/defaults"
	"github.com/l417325749/go-basic/xconf"
	"github.com/mitchellh/mapstructure"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
	"gorm.io/plugin/dbresolver"
)

// dBConfig 数据库配置。
// ConnMaxIdleTime、ConnMaxLifetime、SlowThreshold 使用 time.Duration，配置里写 10m、1h 这种字符串。
type dBConfig struct {
	Master          string        `mapstructure:"master"`
	Slaves          []string      `mapstructure:"slaves"`
	MaxIdleConns    int           `mapstructure:"maxIdleConns"`
	MaxOpenConns    int           `mapstructure:"maxOpenConns"`
	ConnMaxIdleTime time.Duration `mapstructure:"connMaxIdleTime"`
	ConnMaxLifetime time.Duration `mapstructure:"connMaxLifetime"`
	SlowThreshold   time.Duration `mapstructure:"slowThreshold"`
}

const defaultSlowThreshold = 200 * time.Millisecond

var (
	instances = make(map[string]*gorm.DB)
	mu        sync.RWMutex
	once      sync.Once
	initErr   error
)

func initDB(ctx context.Context, config dBConfig, pools *[]*sql.DB) (*gorm.DB, error) {
	if config.Master == "" {
		return nil, errors.New("master configuration is required")
	}
	slow := config.SlowThreshold
	if slow <= 0 {
		slow = defaultSlowThreshold
	}

	openPool := func(dsn string) (gorm.Dialector, error) {
		cfg, err := mysqlDriver.ParseDSN(dsn)
		if err != nil {
			return nil, err
		}
		if cfg.Timeout == 0 {
			cfg.Timeout = 5 * time.Second
		}
		if cfg.ReadTimeout == 0 {
			cfg.ReadTimeout = 5 * time.Second
		}
		connector, err := mysqlDriver.NewConnector(cfg)
		if err != nil {
			return nil, err
		}
		pool := sql.OpenDB(connector)
		*pools = append(*pools, pool)
		applySQLPool(pool, config)
		if err := pool.PingContext(ctx); err != nil {
			return nil, err
		}
		return mysql.New(mysql.Config{Conn: pool}), nil
	}
	master, err := openPool(config.Master)
	if err != nil {
		return nil, fmt.Errorf("connect master: %w", err)
	}
	db, err := gorm.Open(master, &gorm.Config{
		DisableAutomaticPing:   true,
		SkipDefaultTransaction: true,
		PrepareStmt:            true,
		Logger: &DbLog{
			LogLevel:      gormlogger.Info,
			SlowThreshold: slow,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("initialize master: %w", err)
	}

	if len(config.Slaves) > 0 {
		replicas := make([]gorm.Dialector, 0, len(config.Slaves))
		for i, slave := range config.Slaves {
			replica, err := openPool(slave)
			if err != nil {
				return nil, fmt.Errorf("connect replica %d: %w", i+1, err)
			}
			replicas = append(replicas, replica)
		}
		resolver := dbresolver.Register(dbresolver.Config{
			Replicas:          replicas,
			Policy:            dbresolver.RandomPolicy{},
			TraceResolverMode: true,
		})
		if err = db.Use(resolver); err != nil {
			return nil, fmt.Errorf("initialize replicas: %w", err)
		}
	}

	return db, nil
}

func applySQLPool(sqlDB *sql.DB, config dBConfig) {
	if config.MaxIdleConns > 0 {
		sqlDB.SetMaxIdleConns(config.MaxIdleConns)
	}
	if config.MaxOpenConns > 0 {
		sqlDB.SetMaxOpenConns(config.MaxOpenConns)
	}
	if config.ConnMaxIdleTime > 0 {
		sqlDB.SetConnMaxIdleTime(config.ConnMaxIdleTime)
	}
	if config.ConnMaxLifetime > 0 {
		sqlDB.SetConnMaxLifetime(config.ConnMaxLifetime)
	}
}

func Init() error {
	once.Do(func() {
		initErr = setup()
	})
	return initErr
}

func setup() error {
	loaded, err := Open(context.Background(), xconf.Get("mysql"))
	mu.Lock()
	instances = loaded.instances
	mu.Unlock()
	return err
}

// Pools owns all primary and replica pools opened for one configuration.
type Pools struct {
	instances map[string]*gorm.DB
	pools     []*sql.DB
	closeOnce sync.Once
	closeErr  error
}

func (p *Pools) Get(name string) (*gorm.DB, bool) {
	db, ok := p.instances[name]
	return db, ok
}

func (p *Pools) Close() error {
	p.closeOnce.Do(func() { p.closeErr = closePools(p.pools) })
	return p.closeErr
}

func closePools(pools []*sql.DB) error {
	var errs []error
	for _, pool := range slices.Backward(pools) {
		if err := pool.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// Open returns the successfully opened groups even if another group fails.
// The caller owns the returned pools on both success and failure.
func Open(ctx context.Context, raw any) (*Pools, error) {
	loaded := &Pools{instances: make(map[string]*gorm.DB)}
	if raw == nil {
		return loaded, nil
	}
	var dBConfigs map[string]dBConfig
	decoder, err := mapstructure.NewDecoder(&mapstructure.DecoderConfig{
		Result: &dBConfigs, DecodeHook: mapstructure.StringToTimeDurationHookFunc(),
	})
	if err != nil {
		return loaded, err
	}
	if err := decoder.Decode(raw); err != nil {
		return loaded, fmt.Errorf("解析 mysql 配置: %w", err)
	}

	var errs []error
	for _, group := range slices.Sorted(maps.Keys(dBConfigs)) {
		if err := ctx.Err(); err != nil {
			errs = append(errs, err)
			break
		}
		var pools []*sql.DB
		db, err := initDB(ctx, dBConfigs[group], &pools)
		if err != nil {
			errs = append(errs, fmt.Errorf("初始化数据库组 %s: %w", group, errors.Join(err, closePools(pools))))
			continue
		}
		loaded.instances[group] = db
		loaded.pools = append(loaded.pools, pools...)
	}
	return loaded, errors.Join(errs...)
}

func GetDefaultInstance() *gorm.DB {
	return GetInstance("default")
}

func GetInstance(name string) *gorm.DB {
	db, exists := getInstance(name)
	if !exists {
		panic(fmt.Sprintf("数据库实例 %s 不存在", name))
	}
	return db
}

func HasInstance(name string) bool {
	_, exists := getInstance(name)
	return exists
}

func getInstance(name string) (*gorm.DB, bool) {
	if pools, ok := defaults.Get[*Pools]("mysql"); ok {
		return pools.Get(name)
	}
	mu.RLock()
	defer mu.RUnlock()
	db, exists := instances[name]
	return db, exists
}
