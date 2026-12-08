package xmysql

import (
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"time"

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

func initDB(group string, config dBConfig) (*gorm.DB, error) {
	if config.Master == "" {
		return nil, fmt.Errorf("master configuration is required for group %s", group)
	}
	slow := config.SlowThreshold
	if slow <= 0 {
		slow = defaultSlowThreshold
	}

	db, err := gorm.Open(mysql.Open(config.Master), &gorm.Config{
		SkipDefaultTransaction: true,
		PrepareStmt:            true,
		Logger: &DbLog{
			LogLevel:      gormlogger.Info,
			SlowThreshold: slow,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to connect to database for group %s: %w", group, err)
	}

	if len(config.Slaves) > 0 {
		replicas := make([]gorm.Dialector, 0, len(config.Slaves))
		for _, slave := range config.Slaves {
			replicas = append(replicas, mysql.Open(slave))
		}
		resolver := dbresolver.Register(dbresolver.Config{
			Sources: []gorm.Dialector{mysql.New(mysql.Config{
				DSN: config.Master,
			})},
			Replicas:          replicas,
			Policy:            dbresolver.RandomPolicy{},
			TraceResolverMode: true,
		})
		applyResolverPool(resolver, config)
		if err = db.Use(resolver); err != nil {
			if sqlDB, dbErr := db.DB(); dbErr == nil {
				_ = sqlDB.Close()
			}
			return nil, fmt.Errorf("failed to configure slaves for group %s: %w", group, err)
		}
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("failed to get underlying *sql.DB instance: %w", err)
	}
	applySQLPool(sqlDB, config)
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

func applyResolverPool(resolver *dbresolver.DBResolver, config dBConfig) {
	if config.MaxIdleConns > 0 {
		resolver.SetMaxIdleConns(config.MaxIdleConns)
	}
	if config.MaxOpenConns > 0 {
		resolver.SetMaxOpenConns(config.MaxOpenConns)
	}
	if config.ConnMaxIdleTime > 0 {
		resolver.SetConnMaxIdleTime(config.ConnMaxIdleTime)
	}
	if config.ConnMaxLifetime > 0 {
		resolver.SetConnMaxLifetime(config.ConnMaxLifetime)
	}
}

func Init() error {
	once.Do(func() {
		initErr = setup()
	})
	return initErr
}

func setup() error {
	raw := xconf.Get("mysql")
	if raw == nil {
		return nil
	}
	var dBConfigs map[string]dBConfig
	if err := mapstructure.Decode(raw, &dBConfigs); err != nil {
		return fmt.Errorf("解析 mysql 配置: %w", err)
	}

	var errs []error
	loaded := make(map[string]*gorm.DB, len(dBConfigs))
	for group, mysqlConf := range dBConfigs {
		db, err := initDB(group, mysqlConf)
		if err != nil {
			errs = append(errs, fmt.Errorf("初始化数据库组 %s: %w", group, err))
			continue
		}
		loaded[group] = db
	}
	mu.Lock()
	instances = loaded
	mu.Unlock()
	return errors.Join(errs...)
}

func GetDefaultInstance() *gorm.DB {
	return GetInstance("default")
}

func GetInstance(name string) *gorm.DB {
	mu.RLock()
	defer mu.RUnlock()
	db, exists := instances[name]
	if !exists {
		panic(fmt.Sprintf("数据库实例 %s 不存在", name))
	}
	return db
}

func HasInstance(name string) bool {
	mu.RLock()
	defer mu.RUnlock()
	_, exists := instances[name]
	return exists
}
