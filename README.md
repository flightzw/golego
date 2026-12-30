# golego

Go 通用组件库，提供 AIP 风格的列表查询、GORM 扩展以及 Kratos 服务组件。

## 安装

Go 版本要求：1.26.11 或更高版本，与各子模块 `go.mod` 保持一致。

```bash
go get github.com/flightzw/golego/aip/lite
go get github.com/flightzw/golego/aip/standard
go get github.com/flightzw/golego/scalar
go get github.com/flightzw/golego/component/gorm
go get github.com/flightzw/golego/component/kratos
```

仓库采用多模块结构，根目录不设 `go.mod`，各子模块按功能与外部依赖边界独立维护。

## 组件

| 包路径（相对于仓库根目录） | 功能 |
| --- | --- |
| [`aip/lite`](aip/lite/README.md) | 独立模块：AND 过滤、字段类型校验、in/between、分页与 GORM 适配 |
| [`aip/standard`](aip/standard/README.md) | 独立模块：上游 AIP 过滤与排序解析、分页与 GORM 适配 |
| [`scalar`](docs/scalar/design.md) | 独立模块：零依赖的 Scalar API Reference HTML 渲染、配置与通用 HTTP 文档路由注册（`scalar/handler`） |
| `component/gorm` | 独立模块：包含 `tx`（`TxRunner`/`Runner`）、`types`（扩展软删除 `DeletedAt`）与 `plugins`（审计字段注入） |
| `component/kratos` | 独立模块：包含 `middleware/validate`（Protovalidate 请求校验中间件） |

## 分页查询

以下示例使用 standard 模块，接收已初始化的 GORM 数据库连接：

```go
package example

import (
    aip "github.com/flightzw/golego/aip/standard"
    aipgorm "github.com/flightzw/golego/aip/standard/dialect/gorm"
    "gorm.io/gorm"
)

type User struct {
    ID   uint
    Name string
}

func ListUsers(db *gorm.DB) ([]User, int64, error) {
    var users []User
    total, err := aipgorm.FindByPage(db.Model(&User{}), &users,
        aip.ListOffset(0),
        aip.ListLimit(20),
    )
    return users, total, err
}
```

`FindByPage` 返回当前页数据对应的查询错误和满足过滤条件的记录总数。负数偏移量按 0 处理，非正数条数使用 `aip.DefaultPageSize`，默认为 20。

对于实现 `aip.Request` 接口的请求，可使用 `aip.ParsePaginationOptions` 生成查询选项。接口需要提供 `GetPage()`、`GetPageSize()`、`GetSort()` 和 `GetOrder()` 方法；页码和每页条数类型为 `int32`，排序字段和方向类型为 `string`。参数为零值时，默认使用第 1 页、每页 20 条和 `id desc` 排序。两模块的默认配置分别由 lite、standard 自身维护，互不影响。

## 过滤与排序

- 使用 `aip.ParseFilter` 配合 `filtering.Declarations` 解析过滤表达式，再通过 `aip.ListFilter` 传入分页查询。
- 使用 `ordering.OrderBy` 解析排序规则，再通过 `aip.ListOrderBy` 传入分页查询。
- 也可直接通过 `db.Scopes(...)` 使用 `aip/standard/dialect/gorm` 的 `ApplyFilter` 和 `ApplyOrderBy`。
- `WithFilterFieldMap` 和 `WithOrderByFieldMap` 可将公开字段映射到数据库列；字段映射不是白名单，调用方需要自行校验允许查询的字段。

过滤适配支持逻辑组合、比较、字符串包含以及时间戳和时长操作数。不支持的过滤表达式或无效列路径会写入 `db.Error`，可通过 `errors.Is(err, aipgorm.ErrInvalidQuery)` 判断查询转换错误。过滤值使用绑定参数，列名使用标识符引用。

## GORM 组件

`component/gorm` 模块包含三个子包：

- `component/gorm/tx`：提供 `TxRunner` 接口与基于 `context.Context` 传递事务的 `Runner` 实现。
- `component/gorm/types`：扩展 GORM 软删除，支持同步写入 `deleted_id`。
- `component/gorm/plugins`：在创建/更新时从上下文注入审计字段。

### 事务管理

使用 `tx.NewRunner(db)` 创建事务执行器（实现 `tx.TxRunner` 接口），在 `InTx` 回调内通过 `runner.DB(ctx)` 或 `tx.GetTxDBContext(ctx)` 获取绑定事务的 `*gorm.DB`：

```go
import "github.com/flightzw/golego/component/gorm/tx"

runner := tx.NewRunner(db)
err := runner.InTx(ctx, func(txCtx context.Context) error {
    return runner.DB(txCtx).Create(&user).Error
})
```

### 软删除

将模型的删除时间字段声明为 `component/gorm/types` 包中的 `gormx.DeletedAt`，即可使用扩展的软删除行为：

```go
import gormx "github.com/flightzw/golego/component/gorm/types"

type User struct {
    ID        uint
    DeletedID uint
    DeletedAt gormx.DeletedAt
}
```

模型存在数据库列 `deleted_id` 时，软删除会同时将该列设置为记录主键值，并要求模型只有一个主键。默认命名策略下，示例中的 `DeletedID` 对应 `deleted_id`。

### 审计字段注入

通过 `db.Use(plugins.NewAuditPlugin(loadActor, opts...))` 注册插件，`loadActor` 从 `context.Context` 读取实现 `plugins.Actor`（`GetID() int64`、`GetName() string`）的当前操作人。默认字段映射见 `plugins.DefaultAuditFields()`（`CreatorID`、`Creator`、`UpdaterID`、`Updater`），可通过 `plugins.WithAuditFields` 按需覆盖模型字段名或数据库列名。

- 创建操作仅注入创建人字段；更新操作仅注入更新人字段，并保护创建人字段不被覆盖。
- 模型未包含任何审计字段时不会触发操作人读取；包含审计字段但上下文返回 `nil` 时会写入错误并中止写操作。
- 启用 `SkipHooks` 的操作（含 `UpdateColumn` / `UpdateColumns`）跳过审计注入。

## Kratos 组件

### 请求校验

将 `validate.Validator()` 加入 Kratos HTTP 或 gRPC 服务的中间件配置。该中间件对实现 `proto.Message` 的请求执行 Protovalidate 校验，校验失败时返回原因为 `VALIDATOR` 的 BadRequest 错误。校验规则由请求的 Protobuf 定义提供。

## Scalar 文档

`github.com/flightzw/golego/scalar/handler` 提供与 Web 框架解耦的文档路由注册能力（兼容 Kratos HTTP Server 与标准库 `*http.ServeMux`）。

调用 `handler.RegisterScalarDocHTTPServer` 注册文档路由，服务对象需实现 `HandleFunc(path string, h http.HandlerFunc)`。该函数返回 `error`，调用方应在启动时处理；配置校验和页面生成失败时不会注册路由。

`handler.Config.Docs` 提供 JSON 或 YAML 格式的 OpenAPI 文档，`Path` 指定文档页面路径。`SpecURL` 的行为如下：

- 未设置：必须提供 `SpecPath` 和非空的 `Docs`；页面默认通过同源相对路径 `SpecPath`（如 `/openapi.json`）加载原始规范，可直接适配本机、远程访问、HTTPS 与反向代理场景。
- 绝对 HTTP(S) URL 或相对路径：页面通过该地址加载规范；未设置 `SpecPath` 时不要求提供 `Docs`。
- 非法路径（协议相对 URL `//...`、包含凭证、控制字符或危险协议的 URL）：注册时返回错误。

`SpecPath` 控制规范接口：设置为 `/openapi.json` 时，在该路径返回 `Docs` 的原始内容，并根据内容设置 JSON 或 YAML 的响应类型。设置后必须提供非空的 `Docs`；规范接口不解析或校验文档格式。`SpecURL` 非空时优先使用该地址，不影响 `SpecPath` 的注册。

页面路径和规范接口路径必须是无查询参数、片段或路由占位符的绝对路径，且不能相同。调用方需确保它们不与服务器已有路由冲突。`Port` 为可选字段（填写时范围需为 1–65535），仅用于在启动日志中格式化 `http://localhost:<Port>` 地址，不配置服务监听。

可通过 `handler.UseDefaultScalarOptions(title)` 使用默认开发者工具展示策略、Schema 属性保序、页面标题和简体中文配置。

```go
if err := handler.RegisterScalarDocHTTPServer(server, handler.Config{
    Path:     "/docs",
    SpecPath: "/openapi.json",
    Docs:     openAPIDocs,
}, handler.UseDefaultScalarOptions("API 文档")...); err != nil {
    return err
}
```

页面使用 `github.com/flightzw/golego/scalar` 的 `Handler`（内部基于 `Render` 官方 JavaScript API 模式）在注册时生成一次。所有规范均由浏览器通过 URL 加载，避免内嵌转换丢失顶层 `security`、`x-*` 等字段；若传入的 `opts` 中包含其他文档源选项，`Config` 决定的 `SpecURL` 会覆盖前者。规范接口保存 `Docs` 的副本，后续修改原始 `Docs` 或 options 不会更新页面或规范接口。

## 开发检查

可使用根目录提供的 `Makefile` 一键检查全部 5 个独立子模块，或按需执行单个模块命令：

```bash
make test       # 运行全部子模块测试
make test-race  # 运行全部子模块竞态测试
make lint       # 运行全部子模块 golangci-lint 检查
make check      # 等价于 make test && make lint
```

也可分别对各模块执行：

```bash
GOWORK=off go -C aip/lite test ./...
GOWORK=off go -C aip/standard test ./...
GOWORK=off go -C scalar test ./...
GOWORK=off go -C component/gorm test ./...
GOWORK=off go -C component/kratos test ./...
```

仓库提供 `.golangci.yaml`，需使用支持 v2 配置的 golangci-lint。各个独立子模块需分别进入对应目录或使用 `go -C <dir>` 执行测试与检查。
