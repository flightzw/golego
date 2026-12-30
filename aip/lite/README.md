# lite 使用指南

轻量过滤查询：仅支持 AND，提供字段类型校验、操作白名单、字符串匹配、in 和 between。需要 OR、NOT 时可使用 [standard](../standard/README.md)。

## 安装

独立模块，要求 Go 1.26.11 或更高版本，包含 GORM 适配器：

```bash
go get github.com/flightzw/golego/aip/lite
```

## 快速使用

传入已初始化的 GORM 连接。实际应用可在启动时构造并复用 Declarations，支持并发解析。

```go
package example

import (
    "time"

    "github.com/flightzw/golego/aip/lite"
    litegorm "github.com/flightzw/golego/aip/lite/dialect/gorm"
    "gorm.io/gorm"
)

type User struct {
    ID        int64
    Name      string
    Age       int64
    Status    string
    Active    bool
    CreatedAt time.Time
}

func ListUsers(db *gorm.DB, filterText string) ([]User, int64, error) {
    declarations, err := lite.NewDeclarations(
        lite.DeclareInt64Ident("id"),
        lite.DeclareStringIdent("name"),
        lite.DeclareInt64Ident("age"),
        lite.DeclareStringIdent("status"),
        lite.DeclareBoolIdent("active"),
        lite.DeclareDateTimeIdent("created_at"),
        lite.WithSortableFields("id", "created_at"),
    )
    if err != nil {
        return nil, 0, err
    }
    filter, err := declarations.Parse(filterText)
    if err != nil {
        return nil, 0, err
    }
    order, err := declarations.ParseOrderBy("created_at desc")
    if err != nil {
        return nil, 0, err
    }

    var users []User
    total, err := litegorm.FindByPage(db.Model(&User{}), &users,
        lite.ListFilter(filter),
        lite.ListOrderBy(order),
        lite.ListOffset(0),
        lite.ListLimit(20),
    )
    if err != nil {
        return nil, 0, err
    }
    return users, total, nil
}
```

过滤字符串示例：

```text
name : "ali" AND between(age, 18, 60) AND in(status, "active", "pending")
```

## 字段与操作

`DeclareIdent` 注册过滤字段白名单；未知字段、非法类型和重复注册均报错。可用 `Declare<Type>Ident` 省略类型参数：`DeclareStringIdent`、`DeclareInt64Ident`、`DeclareUint64Ident`、`DeclareFloat64Ident`、`DeclareBoolIdent`、`DeclareDateTimeIdent`、`DeclareDateIdent`，均支持 `WithOperators`。字符串使用双引号和 JSON 转义，比较右侧只能是字面量。

| 类型 | 支持操作 |
| --- | --- |
| `TypeString` | `=`、`!=`、`:`、in |
| `TypeBool` | `=`、`!=`、in |
| `TypeInt64`、`TypeUint64`、`TypeFloat64` | `=`、`!=`、范围、in、between |
| `TypeDate`、`TypeDateTime` | `=`、`!=`、范围、in、between |

省略 `WithOperators` 时开放该类型全部基本操作；显式配置通过非零位掩码替换默认集合：

```go
lite.DeclareStringIdent("name",
    lite.WithOperators(lite.OpEqual|lite.OpHasPrefix)),
lite.DeclareInt64Ident("age",
    lite.WithOperators(lite.OpGreaterEqual|lite.OpLess)),
lite.DeclareInt64Ident("score",
    lite.WithOperators(lite.OpRange)),
```

操作位码常量为 `OpEqual`、`OpNotEqual`、`OpLess`、`OpLessEqual`、`OpGreater`、`OpGreaterEqual`、`OpIn`、`OpBetween`，内置组合掩码 `OpDiscrete`（`OpEqual|OpNotEqual|OpIn`）、`OpCompare`（`<`、`<=`、`>`、`>=`）、`OpRange`（`OpCompare|OpBetween`），以及以下字符串操作：

| 配置 | 查询输入 | LIKE 参数 |
| --- | --- | --- |
| `OpHas`（默认） | `name : "ali"` | `%ali%` |
| `OpHasPrefix` | `name : "ali"` | `ali%` |
| `OpHasSuffix` | `name : "ali"` | `%ali` |

同一字段最多选择一种 has 操作。`*` 始终是普通字符，`%`、`_`、`!` 自动转义；不支持客户端 `:prefix`、`:suffix` 语法。

### 枚举值白名单

可通过 `WithValues` 及泛型辅助选项 `WithStringValues`、`WithIntValues`、`WithUintValues` 为 `TypeString`、`TypeInt64`、`TypeUint64` 字段配置离散枚举白名单（底层 `int32` 等 proto 枚举可直接传入 `WithIntValues`）：

```go
lite.DeclareIdent("status", lite.TypeInt64,
    lite.WithOperators(lite.OpEqual|lite.OpNotEqual),
    lite.WithIntValues(StatusPending, StatusActive, StatusDisabled),
)
lite.DeclareStringIdent("method",
    lite.WithStringValues("GET", "POST"),
)
```

配置枚举白名单时，同一字段仅允许配置一次且集合不能为空；值类型与字段声明类型不匹配或用于其他类型字段时在 `NewDeclarations` 阶段报错。默认允许操作收敛为 `OpEqual`、`OpNotEqual`、`OpIn`，显式配置范围、`between` 或 `:` 等非离散操作也会在初始化时报错；查询传入不在白名单中的值返回 `KindValue` 错误。

规则限制：

- 只允许显式大写 AND；函数名 in、between 小写。不支持 OR、NOT、分组、字段间比较或 NULL。
- 同字段的等值、不等值、has、in 各自独占；范围允许一个下界和一个上界。
- between 是双闭区间，下界不得大于上界；同端点仅允许双闭合。OpBetween 与原始上下界操作分别授权。
- 空过滤串不添加 WHERE。解析错误必须处理，不可忽略后使用零值 Filter 查询。

## 日期与日期时间

| 类型 | 输入及转换 |
| --- | --- |
| `TypeDate` | 接受纯日期、RFC3339、time.DateTime；丢弃时间和偏移，保留输入中的年月日，保存为 `lite.Date` |
| `TypeDateTime` | 接受纯日期及配置布局的日期时间，转换为 UTC `time.Time`；不接受 Unix 数值时间戳 |

日期时间默认使用 RFC3339、UTC。可统一配置一个声明集合内所有 TypeDateTime 字段：

```go
declarations, err := lite.NewDeclarations(
    lite.WithTimeLayout(time.DateTime, time.UTC),
    lite.DeclareDateTimeIdent("created_at"),
    lite.DeclareDateTimeIdent("updated_at"),
)
```

无时区的日期时间按配置时区解释；纯日期表示该时区当天零点，不自动扩展为全天范围。带明确偏移的输入按自身偏移解释，前提是配置布局支持该格式。

TypeDate 不受此配置影响，以 `YYYY-MM-DD` 绑定 SQL；可通过 `lite.ParseDate` 构造日期值。非法日期或时间仍报错，区间校验在日期转换之后执行。

## 分页、排序与字段映射

实现 `GetPage() int32`、`GetPageSize() int32`、`GetSort() string`、`GetOrder() string` 的请求，可直接通过 `declarations.ParsePaginationOptions(req)` 生成分页与排序选项；若请求同时实现 `GetFilter() string`（`lite.ListRequest`），可直接用 `declarations.ParseListOptions(req)` 一次解析过滤、分页与排序：

```go
declarations, err := lite.NewDeclarations(
    lite.DeclareStringIdent("name"),
    lite.WithSortableFields("id", "created_at"),
)
opts, err := declarations.ParseListOptions(req)
if err != nil {
    return err
}
total, err := litegorm.FindByPage(db.Model(&User{}), &users, opts...)
```

排序字段白名单独立于过滤字段，同一声明集仅允许配置一次 `WithSortableFields` 且列表不能为空；未配置时，`declarations.ParseOrderBy` / `declarations.ParsePaginationOptions` / `declarations.ParseListOptions` 默认拒绝所有非空排序。

请求分页默认第 1 页、每页 20 条、上限 1000 条、id desc。直接使用 `ListLimit` 不应用请求层上限；`FindByPage` 会补充缺少的 `id asc` 排序。模块默认变量可在启动时配置。

仅解析过滤请求可用 `declarations.ParseFilter(req)`（要求 `GetFilter() string`），解析原始字符串用 `declarations.Parse(filterText)`。

公开字段与数据库列名不同时，可在字段声明中直接通过 `WithColumn` 指定目标列（支持 `title` 或 `users.title`），过滤、排序与 `FindByPage` 均自动生效；解析报错仍返回公开字段名，不泄露底层列名：

```go
declarations, err := lite.NewDeclarations(
    lite.DeclareStringIdent("question", lite.WithColumn("title")),
    lite.WithSortableFields("id", "question"),
)
```

也可在 GORM 适配层通过 `FieldMap` 按查询临时覆盖映射（优先级高于 `WithColumn`）：

```go
fields := litegorm.FieldMap{"display_name": "users.name"}
err := db.Model(&User{}).Scopes(
    litegorm.ApplyFilter(filter, litegorm.WithFilterFieldMap(fields)),
    litegorm.ApplyOrderBy(order, litegorm.WithOrderByFieldMap(fields)),
).Find(&users).Error
```

映射不是白名单；过滤字段仍需注册。需要在 FindByPage 中使用映射时，先将 scope 附加到 DB，再传入分页函数，避免重复添加条件。每次分页使用新的查询链，或自行通过 Session 隔离复用条件。

## 限制与错误

默认限制：输入 8 KiB、32 个条件、单个 in 100 个值、总计 1000 个值。`WithLimits` 可整体替换，所有限制必须为正数；between 按两个条件、两个值计数。

- `errors.Is(err, lite.ErrInvalidFilter)`：过滤解析或校验失败；`errors.As` 可读取 `*lite.Error` 的 Kind、Field 和字节 Offset。
- `errors.Is(err, lite.ErrInvalidOrderBy)` / `errors.Is(err, lite.ErrInvalidPagination)`：排序或分页解析与白名单校验失败。
- `errors.Is(err, litegorm.ErrInvalidQuery)`：SQL 转换或分页选项失败；数据库执行错误按 GORM 原样返回。
- SQLite LIKE 在 NUL 处截断，当前需由应用拒绝 has 输入中的 NUL；大小写行为取决于数据库。

## 检查

在 `aip/lite` 目录运行：

```bash
GOWORK=off go test ./...
```
