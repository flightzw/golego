# golego

Go 通用组件库，提供 AIP 风格的列表查询、GORM 扩展以及 Kratos 服务组件。

## 安装

Go 版本要求：1.26.11 或更高版本，与 `go.mod` 保持一致。

```bash
go get github.com/flightzw/golego
```

AIP 查询分别提供两个独立模块，按需安装；各模块包含自己的 GORM 适配器：

```bash
go get github.com/flightzw/golego/aip/lite
go get github.com/flightzw/golego/aip/standard
```

## 组件

| 包路径（相对于仓库根目录） | 功能 |
| --- | --- |
| [`aip/lite`](aip/lite/README.md) | 独立模块：AND 过滤、字段类型校验、in/between、分页与 GORM 适配 |
| [`aip/standard`](aip/standard/README.md) | 独立模块：上游 AIP 过滤与排序解析、分页与 GORM 适配 |
| `component/gorm/types` | 扩展 GORM 软删除，支持写入 `deleted_id` |
| `component/kratos/middleware/validate` | 使用 Protovalidate 校验 Protobuf 请求 |
| `component/kratos/handler/scalar` | 注册 Scalar API 文档页面和 OpenAPI 规范路由 |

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

## GORM 软删除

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

## Kratos 组件

### 请求校验

将 `validate.Validator()` 加入 Kratos HTTP 或 gRPC 服务的中间件配置。该中间件对实现 `proto.Message` 的请求执行 Protovalidate 校验，校验失败时返回原因为 `VALIDATOR` 的 BadRequest 错误。校验规则由请求的 Protobuf 定义提供。

### Scalar 文档

调用 `scalar.RegisterScalarDocHTTPServer` 注册文档路由，服务对象需实现 `HandleFunc(path string, h http.HandlerFunc)`。

`ScalarConfig.Docs` 提供 OpenAPI 文档内容，`Path` 指定文档页面路径。设置 `SpecURL` 时会在该 URL 的路径上注册规范内容处理器，并让页面通过该 URL 加载规范；未设置时直接将规范内容嵌入页面。`Port` 用于输出访问地址日志，服务监听由调用方配置。

可通过 `scalar.UseDefaultScalarOptions(title)` 使用默认主题、页面标题和简体中文配置。

## 开发检查

```bash
GOWORK=off go test ./...
GOWORK=off go -C aip/lite test ./...
GOWORK=off go -C aip/standard test ./...
golangci-lint run
```

仓库提供 `.golangci.yaml`，需使用支持 v2 配置的 golangci-lint。根模块的 `go test ./...` 不会遍历嵌套模块，应分别运行上述三个测试命令。
