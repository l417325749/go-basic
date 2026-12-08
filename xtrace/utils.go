package xtrace

import (
	"context"
	"crypto/md5"
	"fmt"
	"net"
	"os"
	"sync"
	"time"

	"github.com/bytedance/sonic"
	"github.com/google/uuid"
	"github.com/spf13/cast"
)

type ctxKey struct{ name string }

var (
	traceIDKey   = ctxKey{TraceId}
	startTimeKey = ctxKey{StartTime}
)

var (
	_hostName    string
	_hostIP      string
	hostNameOnce sync.Once
	hostIPOnce   sync.Once
)

// NewCtx 带有新 traceId 的 Context
func NewCtx() context.Context {
	return WithIncomingTrace(context.Background(), "")
}

// SetTrace 补齐链路信息。已有 traceId 和开始时间时保持原值。
func SetTrace(c context.Context) context.Context {
	if c == nil {
		c = context.Background()
	}
	if GetTraceId(c) == "" {
		c = putTraceID(c, NewTraceId())
	}
	if !hasStartTime(c) {
		c = putStartTime(c, time.Now().UnixMilli())
	}
	return c
}

// WithIncomingTrace 写入调用方传入的 traceId。traceID 为空时沿用 context 里已有的值，仍为空则生成新的。
func WithIncomingTrace(c context.Context, traceID string) context.Context {
	if c == nil {
		c = context.Background()
	}
	if traceID == "" {
		traceID = GetTraceId(c)
	}
	if traceID == "" {
		traceID = NewTraceId()
	}
	c = putTraceID(c, traceID)
	if !hasStartTime(c) {
		c = putStartTime(c, time.Now().UnixMilli())
	}
	return c
}

func putTraceID(c context.Context, traceID string) context.Context {
	c = context.WithValue(c, traceIDKey, traceID)
	// 保留字符串 key，已有调用方用 ctx.Value(xtrace.TraceId) 还能读到。
	return context.WithValue(c, TraceId, traceID)
}

func putStartTime(c context.Context, start int64) context.Context {
	c = context.WithValue(c, startTimeKey, start)
	return context.WithValue(c, StartTime, start)
}

// GetTraceId 获取追踪 ID
func GetTraceId(c context.Context) string {
	if c == nil {
		return ""
	}
	if v := c.Value(traceIDKey); v != nil {
		return cast.ToString(v)
	}
	return cast.ToString(c.Value(TraceId))
}

// GetStartTime 获取开始时间。context 中没有时返回当前毫秒时间戳。
func GetStartTime(ctx context.Context) int64 {
	if s, ok := startTimeOf(ctx); ok && s > 0 {
		return s
	}
	return time.Now().UnixMilli()
}

func hasStartTime(ctx context.Context) bool {
	_, ok := startTimeOf(ctx)
	return ok
}

func startTimeOf(ctx context.Context) (int64, bool) {
	if ctx == nil {
		return 0, false
	}
	if v := ctx.Value(startTimeKey); v != nil {
		return cast.ToInt64(v), true
	}
	if v := ctx.Value(StartTime); v != nil {
		return cast.ToInt64(v), true
	}
	return 0, false
}

// NewTraceId 新追踪 ID，格式保持 GO_{hostname}_{md5}
func NewTraceId() string {
	u := uuid.New()
	hash := md5.Sum(u[:])
	return fmt.Sprintf("%s_%s_%x", "GO", GetHostName(), hash)
}

// CostTime 计算耗时, 单位秒
func CostTime(startTime time.Time) float64 {
	return float64(time.Since(startTime).Milliseconds()) / 1000
}

// GetHostName 主机名称
func GetHostName() string {
	hostNameOnce.Do(func() {
		_hostName, _ = os.Hostname()
	})
	return _hostName
}

// GetHostIP 主机内网 IP。取第一块非回环 IPv4 网卡。
func GetHostIP() string {
	hostIPOnce.Do(func() {
		addrs, err := net.InterfaceAddrs()
		if err != nil {
			return
		}
		for _, address := range addrs {
			ipnet, ok := address.(*net.IPNet)
			if !ok || ipnet.IP.IsLoopback() || ipnet.IP.To4() == nil {
				continue
			}
			_hostIP = ipnet.IP.String()
			return
		}
	})
	return _hostIP
}

type mqTraceInfo struct {
	TraceId   string `json:"traceId"`
	StartTime int64  `json:"startTime"`
	Msg       []byte `json:"msg"`
}

func SetMqTraceInfo(c context.Context, msg []byte) []byte {
	mti := mqTraceInfo{
		TraceId:   GetTraceId(c),
		StartTime: GetStartTime(c),
		Msg:       msg,
	}

	bt, err := sonic.Marshal(mti)
	if err != nil {
		return msg
	}
	return bt
}

func GetMqTraceInfo(c context.Context, msg []byte) (context.Context, []byte) {
	if c == nil {
		c = context.Background()
	}
	mti := mqTraceInfo{}
	if err := sonic.Unmarshal(msg, &mti); err != nil {
		return c, msg
	}
	c = putTraceID(c, mti.TraceId)
	c = putStartTime(c, mti.StartTime)
	return c, mti.Msg
}
