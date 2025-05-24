package xtrace

import (
	"context"
	"crypto/md5"
	"fmt"
	"net"
	"os"
	"time"

	"github.com/bytedance/sonic"
	uuid "github.com/satori/go.uuid"
	"github.com/spf13/cast"
)

var _hostName string
var _hostIP string

// NewCtx 新的Context
func NewCtx() context.Context {
	ctx := context.TODO()
	ctx = context.WithValue(ctx, TraceId, NewTraceId())
	ctx = context.WithValue(ctx, StartTime, time.Now().UnixMilli())
	return ctx
}

// SetTrace 链路信息放入Context
func SetTrace(c context.Context) context.Context {
	c = context.WithValue(c, TraceId, NewTraceId())
	c = context.WithValue(c, StartTime, time.Now().UnixMilli())
	return c
}

// GetTraceId 获取追踪ID
func GetTraceId(c context.Context) string {
	return cast.ToString(c.Value(TraceId))
}

// GetStartTime 获取开始时间
func GetStartTime(ctx context.Context) int64 {
	s := cast.ToInt64(ctx.Value(StartTime))
	if s > 0 {
		return s
	}
	return time.Now().UnixMilli()
}

// NewTraceId 新追踪ID
func NewTraceId() string {
	u := uuid.NewV4().Bytes()
	hash := md5.Sum(u)
	return fmt.Sprintf("%s_%s_%x", "GO", GetHostName(), hash)
}

// CostTime 计算耗时, 单位秒
func CostTime(startTime time.Time) float64 {
	return cast.ToFloat64(time.Now().Sub(startTime).Milliseconds()) / 1000
}

// GetHostName 主机名称
func GetHostName() string {
	if _hostName != "" {
		return _hostName
	}

	_hostName, _ = os.Hostname()
	return _hostName
}

// GetHostIP 主机内网IP
func GetHostIP() string {
	if _hostIP != "" {
		return _hostIP
	}
	addrs, err := net.InterfaceAddrs()

	if err != nil {
		return ""
	}

	for _, address := range addrs {
		// 检查ip地址判断是否回环地址
		if ipnet, ok := address.(*net.IPNet); ok && !ipnet.IP.IsLoopback() {
			if ipnet.IP.To4() != nil {
				_hostIP = ipnet.IP.String()
				return _hostIP
			}
		}
	}

	return ""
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
		return []byte{}
	}
	return bt
}

func GetMqTraceInfo(c context.Context, msg []byte) (context.Context, []byte) {
	mti := mqTraceInfo{}
	err := sonic.Unmarshal(msg, &mti)
	if err != nil {
		return c, []byte{}
	}
	c = context.WithValue(c, TraceId, mti.TraceId)
	c = context.WithValue(c, StartTime, mti.StartTime)
	return c, mti.Msg
}
