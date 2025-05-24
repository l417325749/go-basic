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

var (
	instances map[string]*gorm.DB
)

func init() {
	instances = make(map[string]*gorm.DB)
	// 获取多个 GORM 数据库实例
	cf := xconf.GetViper().Get("mysql")
	mysqlConfigs, ok := cf.(map[string]any)
	if !ok {
		fmt.Println("mysql 配置项不是有效的 map")
		return
	}

	for group, mysqlConf := range mysqlConfigs {
		mysqlMap, _ := mysqlConf.(map[string]any)

		master, _ := mysqlMap["master"].(string)

		db, err := gorm.Open(mysql.Open(master), &gorm.Config{
			SkipDefaultTransaction: true,
			PrepareStmt:            true,
			Logger: &DbLog{
				LogLevel: logger.Info,
			},
		})

		if err != nil {
			panic(err)
		}

		// 从库
		if slaves, ok := mysqlMap["slaves"].([]any); ok && len(slaves) > 0 {
			replicas := make([]gorm.Dialector, 0, len(slaves))
			for _, s := range slaves {
				replicas = append(replicas, mysql.Open(s.(string)))
			}

			_ = db.Use(
				dbresolver.Register(dbresolver.Config{
					Sources: []gorm.Dialector{mysql.New(mysql.Config{
						DSN: master,
					})},
					Replicas:          replicas,
					Policy:            dbresolver.RandomPolicy{},
					TraceResolverMode: true,
				}),
			)
		}

		// 在 GORM 上设置连接参数
		sqlDB, err := db.DB()
		if err != nil {
			panic(err)
		}

		if maxIdleConns, ok := mysqlMap["maxIdleConns"].(int); ok && maxIdleConns > 0 {
			sqlDB.SetMaxIdleConns(maxIdleConns)
		}
		if maxOpenConns, ok := mysqlMap["maxOpenConns"].(int); ok && maxOpenConns > 0 {
			sqlDB.SetMaxOpenConns(maxOpenConns)
		}
		if connMaxIdleTime, ok := mysqlMap["connMaxIdleTime"].(time.Duration); ok && connMaxIdleTime > 0 {
			sqlDB.SetConnMaxIdleTime(time.Minute * connMaxIdleTime)
		}
		// 指定连接最大存活时间。ConnMaxLifetime参数用于指定连接在连接池中最长的存活时间，即连接在连接池中的最长存活时间，超过这个时间连接将会被关闭并重新创建。
		if connMaxLifetime, ok := mysqlMap["connMaxLifetime"].(time.Duration); ok && connMaxLifetime > 0 {
			sqlDB.SetConnMaxLifetime(time.Hour * connMaxLifetime)
		}

		instances[group] = db
	}

}

func GetDefaultInstance() *gorm.DB {
	return GetInstance("default")
}

// GetInstance 根据名称获取数据库实例
func GetInstance(name string) *gorm.DB {
	db, exists := instances[name]
	if !exists {
		panic(fmt.Sprintf("database instance %s not found", name))
	}
	return db
}

// HasInstance 检查是否存在指定名称的数据库实例
func HasInstance(name string) bool {
	_, exists := instances[name]
	return exists
}
