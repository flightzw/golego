# standard 使用指南

封装 `go.einride.tech/aip/filtering`、ordering，提供过滤解析、列表选项、分页与 GORM 适配。只需要 AND 和字段规则配置时可使用 [lite](../lite/README.md)。

## 安装

独立模块，要求 Go 1.26.11 或更高版本，包含 GORM 适配器：

```bash
go get github.com/flightzw/golego/aip/standard
```

## 快速使用

传入已初始化的 GORM 连接：

```go
package example

import (
    "time"

    "github.com/flightzw/golego/aip/standard"
    aipgorm "github.com/flightzw/golego/aip/standard/dialect/gorm"
    "go.einride.tech/aip/filtering"
    "go.einride.tech/aip/ordering"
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
    declarations, err := filtering.NewDeclarations(
        filtering.DeclareStandardFunctions(),
        filtering.DeclareIdent("name", filtering.TypeString),
        filtering.DeclareIdent("age", filtering.TypeInt),
        filtering.DeclareIdent("status", filtering.TypeString),
        filtering.DeclareIdent("active", filtering.TypeBool),
        filtering.DeclareIdent("created_at", filtering.TypeTimestamp),
    )
    if err != nil {
        return nil, 0, err
    }
    filter, err := filtering.ParseFilterString(filterText, declarations)
    if err != nil {
        return nil, 0, err
    }
    var order ordering.OrderBy
    if err := order.UnmarshalString("created_at desc"); err != nil {
        return nil, 0, err
    }

    var users []User
    total, err := aipgorm.FindByPage(db.Model(&User{}), &users,
        standard.ListFilter(filter),
        standard.ListOrderBy(order),
        standard.ListOffset(0),
        standard.ListLimit(20),
    )
    if err != nil {
        return nil, 0, err
    }
    return users, total, nil
}
```

过滤字符串示例：

```text
name : "ali" AND (age >= 18 OR active)
```

## 过滤解析

通过 `filtering.DeclareIdent` 注册字段类型，`DeclareStandardFunctions` 注册标准函数。常用类型为 TypeString、TypeInt、TypeFloat、TypeBool、TypeTimestamp、TypeDuration。

字符串使用 `filtering.ParseFilterString(text, declarations)`；实现 `GetFilter() string` 的请求也可使用 `standard.ParseFilter(req, declarations)`。先处理解析错误，再执行查询；空过滤串不添加 WHERE。

当前 GORM 适配器支持：

| 能力 | 示例 |
| --- | --- |
| 逻辑与分组 | `age >= 18 AND (name = "alice" OR active)`、`NOT active` |
| 比较 | `=`、`!=`、`<`、`<=`、`>`、`>=`，受声明类型约束 |
| 字符串包含 | `name : "ali"` |
| 时间戳 | `created_at >= timestamp("2026-12-08T00:00:00Z")` |
| 时长 | TypeDuration 字段与 `duration("30s")` 比较 |

使用时注意：

- 布尔字段使用 `active`、`NOT active`。当前默认声明下不要使用 lite 的 `active = true` 写法。
- OR 优先级高于 AND，建议明确写括号；默认声明不注册空格隐式拼接的 FUZZY，请使用显式 AND。
- 上游解析通过不代表 SQL 转换支持；自定义函数、集合、map 和消息的完整 has 语义不在当前适配范围内。
- `:` 固定转换为 `LIKE '%值%' ESCAPE '!'`，`%`、`_`、`!` 转义为普通字符；`*` 也没有通配符含义，`name = "ali*"` 是精确等值查询。
- 没有 lite 的字段操作白名单、复杂度上限和全局时间布局配置。需要这些限制时由调用方补充，或选择 lite。

## 分页、排序与字段映射

实现 `GetPage() int32`、`GetPageSize() int32`、`GetSort() string`、`GetOrder() string` 的请求，可生成分页选项：

```go
opts, err := standard.ParsePaginationOptions(req)
if err != nil {
    return err
}
opts = append(opts, standard.ListFilter(filter))
total, err := aipgorm.FindByPage(db.Model(&User{}), &users, opts...)
```

请求分页默认第 1 页、每页 20 条、上限 1000 条、id desc。直接使用 ListLimit 不应用请求层上限；FindByPage 会补充缺少的 id asc 排序。模块默认变量可在启动时配置。

排序通过 `ordering.OrderBy.UnmarshalString("created_at desc, id asc")` 解析，排序白名单需单独校验。过滤、排序需要列名映射时：

```go
fields := aipgorm.FieldMap{"display_name": "users.name"}
err := db.Model(&User{}).Scopes(
    aipgorm.ApplyFilter(filter, aipgorm.WithFilterFieldMap(fields)),
    aipgorm.ApplyOrderBy(order, aipgorm.WithOrderByFieldMap(fields)),
).Find(&users).Error
```

映射不是白名单，过滤字段仍需在 declarations 中注册。需要在 FindByPage 中使用映射时，先将 scope 附加到 DB，再传入分页函数，避免重复添加条件。

## 错误与检查

解析错误直接返回，SQL 转换错误写入 `db.Error`，可通过 `errors.Is(err, aipgorm.ErrInvalidQuery)` 判断；数据库错误按 GORM 原样返回。值使用绑定参数，列名经校验后引用。

SQLite LIKE 在 NUL 处截断，当前需由应用拒绝 has 输入中的 NUL；大小写与时间存储行为取决于数据库及驱动。

在 `aip/standard` 目录运行：

```bash
GOWORK=off go test ./...
```
