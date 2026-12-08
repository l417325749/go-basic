package xlog

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/cloudwego/hertz/pkg/common/hlog"
	hertzZerolog "github.com/hertz-contrib/logger/zerolog"
	"github.com/l417325749/go-basic/xconf"
	"github.com/l417325749/go-basic/xtrace"
	"github.com/mitchellh/mapstructure"
	"github.com/redis/go-redis/v9"
	"github.com/rs/zerolog"
	"gopkg.in/natefinch/lumberjack.v2"
)

var (
	logger  zerolog.Logger
	once    sync.Once
	initErr error
)

// 每次读取当前 logger。包级方法值会绑死初始化前的零值 logger，之后的配置不会生效。
func Trace() *zerolog.Event { return logger.Trace() }
func Debug() *zerolog.Event { return logger.Debug() }
func Info() *zerolog.Event  { return logger.Info() }
func Warn() *zerolog.Event  { return logger.Warn() }
func Error() *zerolog.Event { return logger.Error() }
func Fatal() *zerolog.Event { return logger.Fatal() }
func Panic() *zerolog.Event { return logger.Panic() }

type loggerConfig struct {
	LogLevel         string `mapstructure:"log_level"`
	LogCallerEnabled bool   `mapstructure:"log_caller_enabled"`
	LogStdoutEnabled bool   `mapstructure:"log_stdout_enabled"`
	LogFileEnabled   bool   `mapstructure:"log_file_enabled"`
	LogFilePath      string `mapstructure:"log_file_path"`
	LogFileName      string `mapstructure:"log_file_name"`
	LogRedisEnabled  bool   `mapstructure:"log_redis_enabled"`
	LogRedisKey      string `mapstructure:"log_redis_key"`
}

type redisConfig struct {
	Addr        string `mapstructure:"addr"`
	Password    string `mapstructure:"password"`
	DB          int    `mapstructure:"db"`
	LogRedisKey string `mapstructure:"log_redis_key"`
}

type traceHook struct{}

func (traceHook) Run(e *zerolog.Event, _ zerolog.Level, _ string) {
	if e == nil {
		return
	}
	if id := xtrace.GetTraceId(e.GetCtx()); id != "" {
		e.Str(xtrace.TraceId, id)
	}
}

// redisWriter 把日志追加到 Redis List。单次写入有超时，避免日志把业务请求拖住。
type redisWriter struct {
	client *redis.Client
	key    string
}

func (rw *redisWriter) Write(p []byte) (int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if err := rw.client.RPush(ctx, rw.key, string(p)).Err(); err != nil {
		return 0, err
	}
	return len(p), nil
}

func Init() error {
	once.Do(func() {
		initErr = setup()
	})
	return initErr
}

func setup() error {
	var logConf loggerConfig
	if err := decode(xconf.Get("logger"), &logConf); err != nil {
		return fmt.Errorf("解析 logger 配置: %w", err)
	}
	level := zerolog.InfoLevel
	if logConf.LogLevel != "" {
		parsed, err := zerolog.ParseLevel(logConf.LogLevel)
		if err != nil {
			return fmt.Errorf("解析 log_level: %w", err)
		}
		level = parsed
	}
	zerolog.SetGlobalLevel(level)

	writers := make([]io.Writer, 0, 3)
	if logConf.LogStdoutEnabled {
		writers = append(writers, os.Stdout)
	}
	if logConf.LogFileEnabled {
		logDir := logConf.LogFilePath
		if logDir == "" {
			logDir = "runtime/logs"
		}
		if err := os.MkdirAll(logDir, 0o755); err != nil {
			return fmt.Errorf("创建日志目录: %w", err)
		}
		logName := logConf.LogFileName
		if logName == "" {
			logName = "app.log"
		}
		writers = append(writers, &lumberjack.Logger{
			Filename:   filepath.Join(logDir, logName),
			MaxSize:    20,
			MaxBackups: 10,
			MaxAge:     10,
			Compress:   true,
			LocalTime:  true,
		})
	}

	var redisErr error
	if logConf.LogRedisEnabled {
		rw, err := newRedisWriter(logConf)
		if err != nil {
			redisErr = err
		} else {
			writers = append(writers, rw)
		}
	}
	if len(writers) == 0 {
		writers = append(writers, io.Discard)
	}

	event := zerolog.New(zerolog.MultiLevelWriter(writers...)).With().
		Timestamp().
		Str(xtrace.HostIp, xtrace.GetHostIP()).
		Str(xtrace.HostName, xtrace.GetHostName())
	if logConf.LogCallerEnabled {
		event = event.Caller()
	}
	logger = event.Logger().Level(level).Hook(traceHook{})

	hLogger := hertzZerolog.New(
		hertzZerolog.WithCallerSkipFrameCount(5),
		hertzZerolog.WithFormattedTimestamp("2006-01-02 15:04:05.000"),
	)
	hLogger.SetOutput(zerolog.MultiLevelWriter(writers...))
	hLogger.SetLevel(toHlogLevel(level))
	hlog.SetLogger(hLogger)

	return redisErr
}

func newRedisWriter(logConf loggerConfig) (*redisWriter, error) {
	raw := xconf.Get("redis")
	if raw == nil {
		return nil, fmt.Errorf("启用了 redis 日志，但未找到 redis 配置")
	}
	var redisConfigs map[string]redisConfig
	if err := decode(raw, &redisConfigs); err != nil {
		return nil, fmt.Errorf("解析 redis 日志配置: %w", err)
	}
	redisLogConf, ok := redisConfigs["logger"]
	if !ok || redisLogConf.Addr == "" {
		return nil, fmt.Errorf("redis 日志实例 logger 未配置地址")
	}
	key := logConf.LogRedisKey
	if key == "" {
		key = redisLogConf.LogRedisKey
	}
	if key == "" {
		return nil, fmt.Errorf("redis 日志 key 为空")
	}

	client := redis.NewClient(&redis.Options{
		Addr:         redisLogConf.Addr,
		Password:     redisLogConf.Password,
		DB:           redisLogConf.DB,
		DialTimeout:  3 * time.Second,
		ReadTimeout:  3 * time.Second,
		WriteTimeout: 3 * time.Second,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("连接 redis 日志: %w", err)
	}
	return &redisWriter{client: client, key: key}, nil
}

func toHlogLevel(level zerolog.Level) hlog.Level {
	switch level {
	case zerolog.TraceLevel:
		return hlog.LevelTrace
	case zerolog.DebugLevel:
		return hlog.LevelDebug
	case zerolog.WarnLevel:
		return hlog.LevelWarn
	case zerolog.ErrorLevel, zerolog.FatalLevel, zerolog.PanicLevel, zerolog.Disabled:
		return hlog.LevelError
	default:
		return hlog.LevelInfo
	}
}

func decode(raw, out any) error {
	if raw == nil {
		return nil
	}
	return mapstructure.Decode(raw, out)
}
