package xlog

import (
	"context"
	"fmt"
	"os"

	"github.com/cloudwego/hertz/pkg/common/hlog"
	"github.com/l417325749/go-basic/xtrace"

	"io"

	hertzZerolog "github.com/hertz-contrib/logger/zerolog"
	"github.com/l417325749/go-basic/xconf"
	"github.com/redis/go-redis/v9"
	"github.com/rs/zerolog"
	"gopkg.in/natefinch/lumberjack.v2"
)

var (
	logger zerolog.Logger
	Trace  = logger.Trace
	Debug  = logger.Debug
	Info   = logger.Info
	Warn   = logger.Warn
	Error  = logger.Error
	Fatal  = logger.Fatal
	Panic  = logger.Panic
)

// redisWriter 自定义的 Redis 写入器
type redisWriter struct {
	client *redis.Client
	key    string
}

// Write 实现 io.Writer 接口
func (rw *redisWriter) Write(p []byte) (n int, err error) {
	ctx := context.Background()
	err = rw.client.RPush(ctx, rw.key, string(p)).Err()
	if err != nil {
		return 0, err
	}
	return len(p), nil
}

func Init() {
	hLogger := hertzZerolog.New(
		hertzZerolog.WithCallerSkipFrameCount(5),
		hertzZerolog.WithFormattedTimestamp("2006-01-02 15:04:05.000"),
	)

	// 初始化 writers 为空切片
	writers := make([]io.Writer, 0)

	if xconf.GetViper().GetBool("logger.log_stdout_enabled") {
		writers = append(writers, os.Stdout)
	}

	if xconf.GetViper().GetBool("logger.log_file_enabled") {
		// 创建日志目录
		logDir := xconf.GetViper().GetString("logger.log_file_dir")
		if logDir == "" {
			logDir = "runtime/logs"
		}
		err := os.MkdirAll(logDir, os.ModePerm)
		if err != nil {
			panic(fmt.Sprintf("Failed to create log directory: %v\n", err))
		}

		// 获取日志文件名
		logName := xconf.GetViper().GetString("logger.log_file_name")
		if logName == "" {
			logName = "app.log"
		}
		logFile := &lumberjack.Logger{
			Filename:   logDir + "/" + logName, // lumberjack 自动生成 app-日期.log
			MaxSize:    20,                     // 单文件最大 20 MB
			MaxBackups: 10,                     // 最多保留 10 个文件
			MaxAge:     10,                     // 日志保留 10 天
			Compress:   true,                   // 启用压缩
			LocalTime:  true,                   // 使用本地时间切割日志
		}
		writers = append(writers, logFile)
	}

	if xconf.GetViper().GetBool("logger.log_redis_enabled") {
		// 配置 Redis 客户端
		redisClient := redis.NewClient(&redis.Options{
			Addr:     xconf.GetViper().GetString("redis.logger.addr"),
			Password: xconf.GetViper().GetString("redis.logger.password"),
			DB:       xconf.GetViper().GetInt("redis.logger.db"),
		})

		// 检查 Redis 连接
		_, err := redisClient.Ping(context.Background()).Result()
		if err != nil {
			panic(fmt.Sprintf("Failed to connect to Redis: %v\n", err))
		}

		// 创建 Redis 写入器
		rw := &redisWriter{
			client: redisClient,
			key:    xconf.GetViper().GetString("logger.log_redis_key"),
		}
		writers = append(writers, rw)
	}

	// 自定义时间格式
	//zerolog.TimeFieldFormat = "2006-01-02 15:04:05.000"

	// 创建多写入器，同时写入终端、文件和 Redis
	multiWriter := zerolog.MultiLevelWriter(writers...)

	// 配置日志记录器
	event := zerolog.New(multiWriter).With().
		Timestamp().
		Str(xtrace.HostIp, xtrace.GetHostIP()).
		Str(xtrace.HostName, xtrace.GetHostName())
	if xconf.GetViper().GetBool("logger.log_caller_enabled") {
		event = event.Caller()
	}
	logger = event.Logger()

	hLogger.SetOutput(multiWriter)
	hLogger.SetLevel(hlog.LevelDebug)

	hlog.SetLogger(hLogger)
}
