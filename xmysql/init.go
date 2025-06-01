package xmysql

import (
	"fmt"
	"time"

	"github.com/l417325749/go-basic/xconf"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"gorm.io/plugin/dbresolver"
)

// DBConfig 数据库配置结构
type DBConfig struct {
	Master          string        `mapstructure:"master"`
	Slaves          []string      `mapstructure:"slaves"`
	MaxIdleConns    int           `mapstructure:"maxIdleConns"`
	MaxOpenConns    int           `mapstructure:"maxOpenConns"`
	ConnMaxIdleTime time.Duration `mapstructure:"connMaxIdleTime"`
	ConnMaxLifetime time.Duration `mapstructure:"connMaxLifetime"`
}

var (
	// instances 存储所有数据库实例的映射
	instances = make(map[string]*gorm.DB)
)

// initDB 初始化单个数据库实例
func initDB(group string, config DBConfig) error {
	if config.Master == "" {
		return fmt.Errorf("master configuration is required for group %s", group)
	}

	db, err := gorm.Open(mysql.Open(config.Master), &gorm.Config{
		SkipDefaultTransaction: true,
		PrepareStmt:            true,
		Logger: &DbLog{
			LogLevel: logger.Info,
		},
	})

	if err != nil {
		return fmt.Errorf("failed to connect to database for group %s: %v", group, err)
	}

	// 配置从库
	if len(config.Slaves) > 0 {
		replicas := make([]gorm.Dialector, 0, len(config.Slaves))
		for _, slave := range config.Slaves {
			replicas = append(replicas, mysql.Open(slave))
		}

		err = db.Use(
			dbresolver.Register(dbresolver.Config{
				Sources: []gorm.Dialector{mysql.New(mysql.Config{
					DSN: config.Master,
				})},
				Replicas:          replicas,
				Policy:            dbresolver.RandomPolicy{},
				TraceResolverMode: true,
			}),
		)
		if err != nil {
			return fmt.Errorf("failed to configure slaves for group %s: %v", group, err)
		}
	}

	// 配置连接池
	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("failed to get underlying *sql.DB instance: %v", err)
	}

	// 设置连接池参数
	if config.MaxIdleConns > 0 {
		sqlDB.SetMaxIdleConns(config.MaxIdleConns)
	}
	if config.MaxOpenConns > 0 {
		sqlDB.SetMaxOpenConns(config.MaxOpenConns)
	}
	if config.ConnMaxIdleTime > 0 {
		sqlDB.SetConnMaxIdleTime(time.Minute * config.ConnMaxIdleTime)
	}
	if config.ConnMaxLifetime > 0 {
		sqlDB.SetConnMaxLifetime(time.Hour * config.ConnMaxLifetime)
	}

	instances[group] = db
	return nil
}

func init() {
	// 获取MySQL配置
	cf := xconf.GetViper().Get("mysql")
	mysqlConfigs, ok := cf.(map[string]any)
	if !ok {
		fmt.Println("警告: mysql配置项不是有效的map结构")
		return
	}

	// 初始化每个数据库组
	for group, mysqlConf := range mysqlConfigs {
		mysqlMap, ok := mysqlConf.(map[string]any)
		if !ok {
			fmt.Printf("警告: 数据库组 %s 的配置格式无效\n", group)
			continue
		}

		config := DBConfig{
			Master: mysqlMap["master"].(string),
		}

		// 解析从库配置
		if slaves, ok := mysqlMap["slaves"].([]any); ok {
			for _, s := range slaves {
				if slaveStr, ok := s.(string); ok {
					config.Slaves = append(config.Slaves, slaveStr)
				}
			}
		}

		// 解析连接池配置
		if maxIdleConns, ok := mysqlMap["maxIdleConns"].(int); ok {
			config.MaxIdleConns = maxIdleConns
		}
		if maxOpenConns, ok := mysqlMap["maxOpenConns"].(int); ok {
			config.MaxOpenConns = maxOpenConns
		}
		if connMaxIdleTime, ok := mysqlMap["connMaxIdleTime"].(time.Duration); ok {
			config.ConnMaxIdleTime = connMaxIdleTime
		}
		if connMaxLifetime, ok := mysqlMap["connMaxLifetime"].(time.Duration); ok {
			config.ConnMaxLifetime = connMaxLifetime
		}

		// 初始化数据库实例
		if err := initDB(group, config); err != nil {
			fmt.Printf("初始化数据库组 %s 失败: %v\n", group, err)
		}
	}
}

// GetDefaultInstance 获取默认数据库实例
func GetDefaultInstance() *gorm.DB {
	return GetInstance("default")
}

// GetInstance 根据名称获取数据库实例
func GetInstance(name string) *gorm.DB {
	db, exists := instances[name]
	if !exists {
		panic(fmt.Sprintf("数据库实例 %s 不存在", name))
	}
	return db
}

// HasInstance 检查是否存在指定名称的数据库实例
func HasInstance(name string) bool {
	_, exists := instances[name]
	return exists
}
