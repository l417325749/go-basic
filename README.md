# go-basic

go-basic 是面向 Go 后端服务的基础组件库，提供配置加载、结构化日志、MySQL 和 Redis 连接、HTTP 客户端、链路标识、Nacos 服务发现以及机器人告警。业务项目可以按需引用各个包，也可以通过统一入口完成初始化。

## 环境与安装

模块路径为 `github.com/l417325749/go-basic`。请使用 Go 1.24.2 或 Go 1.24 系列的更新补丁版本。当前的 Sonic v1.13.2 依赖在 Go 1.25 及以上版本会遇到编译兼容问题。

在已有的 Go 模块中执行：

```sh
go get github.com/l417325749/go-basic
```

## 快速开始

在业务程序的运行目录下创建 `conf/conf.yaml`。以下配置只启用标准输出日志，可在本地直接启动。

```yaml
logger:
  log_level: info
  log_stdout_enabled: true
```

将以下示例保存为 `main.go`，在同一目录执行 `go run .`。

```go
package main

import (
	"log"

	"github.com/l417325749/go-basic/xbootstrap"
	"github.com/l417325749/go-basic/xlog"
	"github.com/l417325749/go-basic/xtrace"
)

func main() {
	if err := xbootstrap.KitexInit(); err != nil {
		log.Fatal(err)
	}
	defer func() {
		if err := xbootstrap.KitexClose(); err != nil {
			log.Print(err)
		}
	}()

	ctx := xtrace.NewCtx()
	xlog.Info().Ctx(ctx).Msg("服务初始化完成")
}
```

`xbootstrap.KitexInit()` 在全部组件启动成功后发布进程默认实例。失败时回收本次已创建的资源，可修正配置后重试。服务停止接收并处理完在途请求后调用 `KitexClose()`。需要由业务持有实例时，可使用 `xbootstrap.Start(ctx)`，通过返回的 `Runtime` 访问配置、日志和客户端，并调用 `Runtime.Close()` 关闭。缺少 `mysql` 或 `redis` 配置时会跳过相应连接。只初始化部分包时，先调用 `xconf.Init()`，再初始化所用组件。

## 模块一览

| 包 | 功能与入口 |
| --- | --- |
| [xbootstrap](xbootstrap) | `KitexInit()` 统一初始化常用组件。 |
| [xconf](xconf) | `Init()` 读取本地 YAML，并按配置拉取和监听 Nacos；`Get(key)` 读取顶层配置。 |
| [xlog](xlog) | 基于 zerolog 的结构化日志，支持标准输出、滚动文件和 Redis List；使用 `Ctx(ctx)` 关联链路 ID。 |
| [xmysql](xmysql) | 基于 GORM 的分组连接和连接池，支持读写分离及慢查询日志。 |
| [xredis](xredis) | 基于 go-redis 的分组连接，初始化时检查连通性，可启用命令日志。 |
| [xhttp](xhttp) | 提供 `NewFastHttpBuilder()`、`DefaultRestyClient`、Hertz HTTP/SSE 客户端和 `HertzTraceMiddleware()`。 |
| [xtrace](xtrace) | `NewCtx()` 和 `SetTrace(ctx)` 为上下文设置链路 ID；`SetMqTraceInfo` 和 `GetMqTraceInfo` 用于消息队列链路传递。 |
| [xregistry](xregistry) | `GetNacosIClient()` 按需创建 Nacos Naming 客户端，用于服务注册与发现。 |
| [xalarm](xalarm) | `New(ctx)` 创建告警消息，支持飞书和钉钉机器人。 |

## 可选配置

### MySQL 和 Redis

按需将相应配置段加入 `conf/conf.yaml`。启用后，启动时需要相应服务可连接。

```yaml
mysql:
  default:
    master: "app:YOUR_PASSWORD@tcp(127.0.0.1:3306)/app?parseTime=true"
    maxIdleConns: 5
    maxOpenConns: 20
    slowThreshold: 200ms

redis:
  default:
    addr: "127.0.0.1:6379"
    db: 0
    dial_timeout: 3s
    log_enabled: false
    log_args: false
```

- MySQL 可使用 `slaves` 配置只读副本的 DSN 列表。MySQL 和 Redis 的时长字段支持 Go 时长字符串及纳秒整数，例如 `200ms` 或 `200000000`。
- 两个包均提供 `GetDefaultInstance()`、`GetInstance(name)` 和 `HasInstance(name)`。默认组名为 `default`。读取可选组前可用 `HasInstance(name)` 检查，直接读取缺失的组会触发 panic。

### 日志输出

日志文件输出通过 `logger.log_file_enabled` 启用，默认写入 `runtime/logs/app.log`。Redis 日志通过 `logger.log_redis_enabled` 启用，连接取自 `redis.logger`，列表键可设在 `logger.log_redis_key` 或 `redis.logger.log_redis_key`。

HTTP 日志默认记录方法、脱敏 URL、状态码、耗时和链路 ID。设置 `http.log_body: true` 可记录脱敏并截断后的 JSON 对象和数组，其他正文只记录省略标记。Redis 开启命令日志后默认省略参数，可用各连接组的 `log_args` 显式开启。MySQL 日志保留 SQL 占位符，查询请通过绑定参数传值。

FastHTTP 的 `DoResponse()` 返回 HTTP 状态码和独立持有的响应体，包含非 2xx 响应。原有 `Do()` 返回响应体。FastHTTP 在发送前检查上下文，发送途中受请求超时和上下文 deadline 限制。需要立即响应在途取消时可使用 Resty。

### Nacos

```yaml
nacos:
  host: "127.0.0.1"
  http_port: 8848
  grpc_port: 9848
  namespace_id: ""
  configs:
    - data_key: feature_flags
      data_id: feature-flags.yaml
      group: DEFAULT_GROUP
```

- `xconf` 在设置 `nacos.host` 后，按 `data_id` 和 `group` 拉取 YAML，并把整个映射存到 `data_key`。例如，通过 `xconf.Get("feature_flags")` 读取。远程内容变更时会替换该键对应的映射，已初始化的 MySQL、Redis 和日志组件继续使用启动时的配置。
- `xconf.Get` 返回独立副本，无效的远程 YAML 会保留上一次有效值。关闭运行实例时取消其配置监听。
- 使用服务注册与发现时，先初始化 `xconf`，再调用 `xregistry.GetNamingClient()`。首次创建失败时可重试，退出时调用 `xregistry.Close()`。`xregistry.GetNacosIClient()` 继续在失败时返回 `nil`。

### 机器人告警

```yaml
alarm:
  default:
    enabled: false
    type: feishu
    token: "YOUR_WEBHOOK_TOKEN"
    secret: "YOUR_SIGNING_SECRET"
```

`type` 支持 `feishu` 和 `ding`。填入机器人信息并将 `enabled` 设为 `true` 后，可通过 `xalarm.New(ctx).SetTitle("任务失败").AppendItem(map[string]any{"任务": "同步数据"}, "详情").Send()` 异步发送，错误会写入日志。需要等待结果时调用 `SendContext(ctx)`，可获取取消、传输、HTTP 或机器人拒绝错误。缺失或禁用的告警组会跳过发送。可用 `SetGroup(name)` 选择其他告警组。

## 本地测试

在仓库根目录执行：

```sh
go test ./...
```

常规测试无需启动 MySQL、Redis 或 Nacos。运行本机集成测试时，通过环境传入 `GO_BASIC_TEST_MYSQL_DSN` 或 `GO_BASIC_TEST_NACOS_HOST` 后执行 `go test ./xbootstrap -run '^TestIntegration' -count=1`。Nacos 使用 HTTP 端口 `8848` 和 gRPC 端口 `9848`，宿主机使用自定义 gRPC 映射时设置 `GO_BASIC_TEST_NACOS_GRPC_PORT`。测试会清理临时 Nacos 配置。
