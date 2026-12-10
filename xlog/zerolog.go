package xlog

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/cloudwego/hertz/pkg/common/hlog"
	hertzZerolog "github.com/hertz-contrib/logger/zerolog"
	"github.com/l417325749/go-basic/internal/defaults"
	"github.com/l417325749/go-basic/xconf"
	"github.com/l417325749/go-basic/xtrace"
	"github.com/mitchellh/mapstructure"
	"github.com/redis/go-redis/v9"
	"github.com/rs/zerolog"
	"gopkg.in/natefinch/lumberjack.v2"
)

var (
	local   atomic.Pointer[Output]
	once    sync.Once
	initErr error
)

// 每次读取当前 logger。包级方法值会绑死初始化前的零值 logger，之后的配置不会生效。
func Trace() *zerolog.Event { return current().Trace() }
func Debug() *zerolog.Event { return current().Debug() }
func Info() *zerolog.Event  { return current().Info() }
func Warn() *zerolog.Event  { return current().Warn() }
func Error() *zerolog.Event { return current().Error() }
func Fatal() *zerolog.Event { return current().Fatal() }
func Panic() *zerolog.Event { return current().Panic() }

var discarded = zerolog.New(io.Discard)

func current() *zerolog.Logger {
	if output, ok := defaults.Get[*Output]("logger"); ok {
		return &output.Logger
	}
	if output := local.Load(); output != nil {
		return &output.Logger
	}
	return &discarded
}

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
		output, err := Open(context.Background(), xconf.Get("logger"), xconf.Get("redis"))
		if output != nil {
			local.Store(output)
			output.InstallHertz()
		}
		initErr = err
	})
	return initErr
}

// Output owns the configured log writers.
type Output struct {
	Logger    zerolog.Logger
	hertz     hlog.FullLogger
	mu        sync.RWMutex
	writer    io.Writer
	closers   []io.Closer
	closeOnce sync.Once
	closeErr  error
}

func (o *Output) Write(p []byte) (int, error) {
	o.mu.RLock()
	defer o.mu.RUnlock()
	return o.writer.Write(p)
}

func (o *Output) Close() error {
	o.closeOnce.Do(func() {
		o.mu.Lock()
		o.writer = io.Discard
		o.mu.Unlock()
		var errs []error
		for _, writer := range slices.Backward(o.closers) {
			if err := writer.Close(); err != nil {
				errs = append(errs, err)
			}
		}
		o.closeErr = errors.Join(errs...)
	})
	return o.closeErr
}

// InstallHertz installs the logger before serving traffic and returns its restore function.
func (o *Output) InstallHertz() func() {
	previous := hlog.DefaultLogger()
	hlog.SetLogger(o.hertz)
	return func() { hlog.SetLogger(previous) }
}

// Open configures log writers without changing the process defaults.
// When the Redis writer fails, the caller still owns the other writers.
func Open(ctx context.Context, raw, redisRaw any) (*Output, error) {
	var logConf loggerConfig
	if err := decode(raw, &logConf); err != nil {
		return nil, fmt.Errorf("解析 logger 配置: %w", err)
	}
	level := zerolog.InfoLevel
	if logConf.LogLevel != "" {
		parsed, err := zerolog.ParseLevel(logConf.LogLevel)
		if err != nil {
			return nil, fmt.Errorf("解析 log_level: %w", err)
		}
		level = parsed
	}

	output := &Output{}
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
			return nil, fmt.Errorf("创建日志目录: %w", err)
		}
		logName := logConf.LogFileName
		if logName == "" {
			logName = "app.log"
		}
		file := &lumberjack.Logger{
			Filename:   filepath.Join(logDir, logName),
			MaxSize:    20,
			MaxBackups: 10,
			MaxAge:     10,
			Compress:   true,
			LocalTime:  true,
		}
		writers = append(writers, file)
		output.closers = append(output.closers, file)
	}

	var redisErr error
	if logConf.LogRedisEnabled {
		rw, err := newRedisWriter(ctx, redisRaw, logConf)
		if err != nil {
			redisErr = err
		} else {
			writers = append(writers, rw)
			output.closers = append(output.closers, rw.client)
		}
	}
	if len(writers) == 0 {
		writers = append(writers, io.Discard)
	}

	output.writer = zerolog.MultiLevelWriter(writers...)
	event := zerolog.New(output).With().
		Timestamp().
		Str(xtrace.HostIp, xtrace.GetHostIP()).
		Str(xtrace.HostName, xtrace.GetHostName())
	if logConf.LogCallerEnabled {
		event = event.Caller()
	}
	output.Logger = event.Logger().Level(level).Hook(traceHook{})

	hLogger := hertzZerolog.New(
		hertzZerolog.WithCallerSkipFrameCount(5),
		hertzZerolog.WithFormattedTimestamp("2006-01-02 15:04:05.000"),
	)
	hLogger.SetOutput(output)
	hLogger.SetLevel(toHlogLevel(level))
	output.hertz = hLogger

	return output, redisErr
}

func newRedisWriter(ctx context.Context, raw any, logConf loggerConfig) (*redisWriter, error) {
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
		Addr:                  redisLogConf.Addr,
		Password:              redisLogConf.Password,
		DB:                    redisLogConf.DB,
		DialTimeout:           3 * time.Second,
		ReadTimeout:           3 * time.Second,
		WriteTimeout:          3 * time.Second,
		ContextTimeoutEnabled: true,
	})
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("连接 redis 日志: %w", errors.Join(err, client.Close()))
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
