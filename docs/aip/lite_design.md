# lite 过滤查询设计

本文记录 lite 已实现的过滤语法、校验规则及 GORM 适配行为，并列出验证要求。列表选项、分页和排序接口同时参照 `standard` 提供，使用 lite 自身的类型。

## 1. 目标与定位

提供独立模块 `github.com/flightzw/golego/aip/lite`，实现语法受限、结果确定的轻量过滤查询。模块包含解析器和 GORM 适配器，不依赖 standard 或父级 golego 模块。

- 条件之间仅允许显式 `AND`。
- 同一公开字段只允许一种查询方式；范围查询最多允许一个下界和一个上界，其他方式最多一个条件。
- 支持等值、不等值、单侧与双侧范围、字符串匹配和集合成员匹配，提供双闭区间简写 `between(...)`。
- 字符串 `:` 默认执行包含匹配，后端可按字段配置前缀或后缀匹配。
- 不识别通配符，`*` 始终是普通字符。
- 拒绝条件分组、逻辑嵌套、字段间比较，以及除 `in(...)`、`between(...)` 外的其他函数调用。
- 解析结果不依赖 CEL、Protobuf 表达式或 GORM；通过独立适配器生成数据库查询。
- 保留现有 `standard` 包及其接口，不隐式转换两种过滤类型。

lite 借鉴 [AIP-160](https://google.aip.dev/160) 的过滤语法，但不声明完整兼容。其主要区别是只允许 AND、字符串等值比较不处理通配符、`:` 仅用于按后端字段配置执行的字符串匹配，以及增加自定义 `in(...)`、`between(...)` 函数。

## 2. 查询语法

### 2.1 支持的条件

| 能力 | 示例 | 语义 |
| --- | --- | --- |
| 等值 | `name = "alice"` | 精确匹配 |
| 不等值 | `status != "deleted"` | 精确排除 |
| 范围 | `age >= 18 AND age < 60` | 支持单侧范围或一个下界与一个上界的组合 |
| 双闭区间 | `between(age, 18, 60)` | 等价于 `age >= 18 AND age <= 60` |
| 字符串匹配 | `name : "ali"` | 默认包含字面量 `ali`；可按字段配置前缀或后缀模式 |
| 集合成员 | `in(status, "active", "pending")` | 等于任一候选值 |
| 布尔值 | `enabled = true` | 显式布尔比较 |

可以组合不同条件：

```text
name : "ali" AND age >= 18 AND in(status, "active", "pending")
```

### 2.2 文法

以下文法省略 token 之间的可选空白：

```ebnf
filter     = [condition, {"AND", condition}];
condition  = field, comparison, literal
           | "in", "(", field, ",", literal, {",", literal}, ")"
           | "between", "(", field, ",", literal, ",", literal, ")";
comparison = "=" | "!=" | "<" | "<=" | ">" | ">=" | ":";
field      = identifier, {".", identifier};
identifier = (letter | "_"), {letter | digit | "_"};
literal    = string | number | "true" | "false";
```

词法约定：

- `letter` 和 `digit` 分别限定为 ASCII 字母和数字。
- `AND` 固定为大写，函数名 `in`、`between` 和布尔字面量固定为小写。
- 字段名区分大小写；关键字不能作为字段名片段。
- 字符串必须使用双引号，转义规则采用 JSON 字符串规则。
- 数字采用 JSON 数字形式，支持负数、小数和指数；不支持前导 `+`、十六进制或非有限数。
- 支持 token 之间的空格、制表符和换行；相邻条件之间必须出现 `AND`。
- 空字符串或纯空白输入得到空过滤条件。
- 必须消费完整输入；尾随内容和未闭合字符串均报错。

字符串中的 `AND`、逗号和括号属于字符串内容，不参与条件拆分。实现不能依赖 `strings.Split` 解析表达式。

### 2.3 明确拒绝的语法

```text
name = "alice" OR age >= 18
NOT enabled = true
name = "alice" age >= 18
name = "alice" AND (age >= 18)
age >= minimum_age
18 <= age
status IN ("active", "pending")
in(status)
in(status, other_status)
in(status, in(other, "value"))
age BETWEEN 18 AND 60
between(age, 18)
between(age, 18, 60, 80)
between(age, minimum_age, 60)
between(age, 18, between(other, 20, 60))
```

括号只用于 `in(...)`、`between(...)`，不支持条件分组、嵌套函数、列表参数、子查询、中缀 `BETWEEN`、`NOT IN`、裸布尔字段或其他函数。负数字面量的 `-` 不属于逻辑否定。

### 2.4 同一字段的条件组合限制

一条过滤表达式内，同一公开字段只能使用一种查询方式。等值、不等值、字符串匹配或集合成员查询各自独占字段；范围查询允许最多一个下界和一个上界。`between(...)` 同时占用上下界，不能再与同字段的其他条件组合。重复条件不合并、不覆盖。

| 同字段组合 | 处理 |
| --- | --- |
| `age >= 18 AND age < 60` | 允许：一个下界和一个上界 |
| `age < 60 AND age >= 18` | 允许：条件顺序不影响含义 |
| `age > 18 AND age >= 20` | 拒绝：重复下界 |
| `age < 60 AND age <= 50` | 拒绝：重复上界 |
| `age = 18 AND age < 60` | 拒绝：等值与范围混用 |

以下其他重复或混用表达式也拒绝：

```text
age = 18 AND age >= 10
age = 18 AND age = 18
status != "deleted" AND status != "disabled"
name : "ali" AND name = "alice"
in(status, "active") AND status = "pending"
in(status, "active") AND in(status, "pending")
between(age, 18, 60) AND age >= 20
age = 18 AND between(age, 18, 60)
between(age, 18, 60) AND between(age, 20, 50)
```

校验约定：

- 使用 DeclareIdent 注册的、区分大小写的完整公开字段名作为唯一键，包括点号字段；不只比较最后一个名称片段。
- 普通比较、字符串 `:`、`in(...)` 和 `between(...)` 共用同一套字段条件状态记录，不允许通过更换操作符或调用形式绕过限制。
- `=`、`!=`、`:`、`in(...)` 各自独占字段，不能与同字段的任何其他条件组合，即使条件完全相同也报错。
- `>`、`>=` 占用下界，`<`、`<=` 占用上界；同方向只能出现一次，不进行择严合并。
- `between(...)` 原子地占用该字段的上下界，要求字段此前未被使用；不允许在已有单侧范围上补入 between，即使边界相同也拒绝。
- 范围组合仅适用于数字、Date 和 DateTime 字段；String 和 Bool 仍不支持范围查询。
- 发现重复下界、重复上界或查询方式混用时，返回字段条件冲突错误，报告字段及造成冲突的条件的字段名起始字节位置；不返回部分 Filter。
- 此校验在 Declarations 中完成，不依赖后续数据库列名映射。不同公开字段若映射到同一数据库列，不视为同一公开字段；需要禁止这种情况时由后端避免注册别名。
- 单个 `in(...)` 内出现重复候选值不算重复条件，继续遵循集合成员匹配的规则。

双侧范围还需进行端点校验：

| 表达式 | 处理 |
| --- | --- |
| `age >= 60 AND age < 18` | 拒绝：下界大于上界 |
| `age > 18 AND age <= 18` | 拒绝：相同端点未同时包含，区间为空 |
| `age >= 18 AND age <= 18` | 允许：两端均包含的单值区间 |

- 下界小于上界时接受；下界等于上界时仅接受 `>=` 与 `<=` 的组合。
- 按字段的类型化值比较端点，不按原始字符串比较；整数不转换为 Float64，时间按解析并归一化后的时间点比较。
- 比较端点不使用减法，避免整数溢出；Float64 按解析后的值直接比较，不引入 epsilon 或近似相等规则。
- 端点校验不推理整数离散性或数据库存储精度造成的空结果，例如整数条件 `age > 18 AND age < 19` 允许解析，由数据库返回空结果。
- 非法端点组合返回区间错误，报告字段及补齐另一侧边界的条件位置，条件书写顺序不影响校验结果。

SQL 仍通过两个比较条件用 AND 拼接，`between(...)` 作为双闭区间简写展开为相同模型，不将双闭合的单值区间自动改写为等值查询。

## 3. 字符串匹配

### 3.1 不支持通配符

所有运算符中的 `*`、`%`、`_` 都按普通字符解释，不提供 `\*` 专用转义。

| 表达式 | 行为 |
| --- | --- |
| `name = "ali*"` | 精确匹配文本 `ali*` |
| `name : "ali*"` | 包含文本 `ali*` |
| `name : "50%"` | 包含文本 `50%` |
| `in(name, "ali*", "bob")` | 精确匹配 `ali*` 或 `bob` |

上表中的 `:` 示例使用默认包含模式；配置为前缀或后缀模式后，星号仍是普通字符。

按照 JSON 字符串规则，过滤串中的 `"ali\*"` 是非法转义，应返回语法错误。要匹配星号直接写 `"ali*"`；要匹配反斜杠后接星号，写 `"ali\\*"`。

### 3.2 `:` 操作符

默认行为与 `standard/dialect/gorm` 当前实现一致，并允许后端按字段选择匹配模式：

- 左侧必须为已注册的字符串字段，右侧必须为字符串字面量。
- 根据后端字段配置执行字面量包含、前缀或后缀匹配，默认包含匹配。
- 不支持集合、map、消息的 has 或存在性检查。
- 查询文本不能指定或覆盖模式；不提供正则或通配符匹配。

SQL 示例：

```text
name : "50%"
```

```sql
WHERE name LIKE ? ESCAPE '!'
-- 绑定参数：%50!%%
```

模式生成规则为：先将字面值中的 `!`、`%`、`_` 分别转义为 `!!`、`!%`、`!_`，再根据字段模式添加 SQL 通配符。`*` 不需要特殊处理。

| 后端模式 | `name : "ali"` 的绑定参数 | 含义 |
| --- | --- | --- |
| `OpHas`（默认） | `%ali%` | 包含 `ali` |
| `OpHasPrefix` | `ali%` | 以 `ali` 开头 |
| `OpHasSuffix` | `%ali` | 以 `ali` 结尾 |

三种模式均使用 `LIKE ? ESCAPE '!'`，均对输入字面值转义。例如前缀模式下，`name : "50%"` 的绑定参数为 `50!%%`。

空字符串 `name : ""` 保持 LIKE 语义：包含模式生成 `%%`，前缀或后缀模式生成 `%`，均匹配非 NULL 的字符串。大小写行为服从数据库列的排序规则。

### 3.3 后端字段配置

通过 DeclareIdent 的 WithOperators 参数，在注册字段时选择 `:` 操作类型：

```go
lite.DeclareIdent("name", lite.TypeString, lite.WithOperators(lite.OpHasPrefix))
lite.DeclareIdent("email", lite.TypeString, lite.WithOperators(lite.OpHasSuffix))
```

- 仅 String 字段可以注册 OpHas、OpHasPrefix、OpHasSuffix，其他类型均拒绝。
- 未指定 WithOperators 时 `:` 使用 OpHas，执行包含匹配；前缀和后缀替换该字段 `:` 的含义，不是客户端可以额外选择的操作。
- 同一字段最多选择一种 `:` 操作，多种 has 操作按位组合时在构造时报错。
- 模式只影响 `:`，不影响 `=`、`!=` 和 `in(...)` 的精确匹配语义。
- 后端负责在接口文档中说明各字段的匹配模式，同一字段在同一 Declarations 中只有一种模式。
- 三种后端操作对应相同的客户端语法 `:`，请求不能指定 `:prefix` 或 `:suffix`。解析时将 `:` 转换为字段注册的操作标识，随 Filter 传给数据库适配器，无需额外的 MatchMode。
- WithOperators 仍覆盖默认白名单；上例仅允许 `:`，需要等值、不等值或 in 时必须同时列出相应操作。

## 4. 集合与区间函数

### 4.1 集合成员函数 `in(...)`

使用 AIP 支持的函数调用形式扩展 `in`，不提供中缀 `IN`：

```text
in(id, 1, 2, 3)
in(status, "active", "pending") AND age >= 18
```

`in` 是 lite 自定义函数，不是 AIP 标准内置函数。

- 第一个参数必须是已注册字段。
- 后续至少有一个字面量，所有值均须符合字段类型。
- 不接受字段引用、嵌套调用、数组或尾随逗号。
- 字符串按精确值匹配，不进行包含或通配符解释。
- 重复值允许，不改变匹配语义；输入数量限制在任何去重之前检查。
- SQL 使用参数化 `IN (...)`；列表内部为任选其一，列表条件与其他条件之间仍只使用 AND。

### 4.2 双闭区间函数 `between(...)`

使用固定三个参数的函数形式表达双闭区间，不提供中缀 BETWEEN：

```text
between(age, 18, 60) AND status = "active"
```

`between` 是 lite 自定义函数，不是 AIP 标准内置函数。

- 第一个参数必须是已注册的数字、Date 或 DateTime 字段，第二、第三个参数依次为下界和上界，均须是符合字段类型的字面量。
- 固定采用双闭区间，即 `field >= lower AND field <= upper`，不接受额外的开闭标记参数。
- 对两个值先执行类型转换，再复用第 2.4 节的区间端点校验；下界大于上界时报错，相等时允许。
- 两个时间端点统一应用该字段的时间布局和时区配置。
- 不接受字符串字段、布尔字段、字段间比较、数组参数、嵌套函数或尾随逗号。
- 同时占用该字段的上下界，拒绝与同字段任何其他条件组合，前后顺序不影响冲突判定。
- 解析后展开为两个范围条件，不增加独立的 Filter 操作符或数据库条件类型；GORM 仍生成两个比较表达式，通过 AND 组合。
- 数量限制按展开后的两个条件和两个值计数；原始函数中的字段名只出现一次，不触发内部生成条件之间的重复检测。
- 函数参数数目错误或类型错误报告对应输入位置；端点错误报告上界字面量位置，字段冲突报告引发冲突的源条件字段名位置，不暴露内部展开位置。

开区间和半开区间继续使用显式上下界。例如配置 `time.DateTime` 的时间字段可以写为：

```text
created_at >= "2026-12-08 00:00:00" AND created_at < "2026-12-09 00:00:00"
```

## 5. 字段与类型

通过 `DeclareIdent(field string, typ Type, options ...IdentOption) DeclarationOption` 逐个注册公开字段及类型。字段选项通过 WithOperators 显式覆盖操作白名单，同时选择 `:` 的包含、前缀或后缀行为。已注册字段构成查询白名单。`NewDeclarations` 统一接收 DeclarationOption，日期时间解析规则另由 WithTimeLayout 在整个声明集合中统一配置。

- 字段名称和类型在执行注册 option 时检查，非法配置直接返回构造错误。
- 同一字段只允许注册一次，即使两次声明的类型相同也拒绝，不覆盖已有声明。
- 匹配模式与字段在同一个声明内校验和注册；全局日期时间规则可出现在任意位置，不再携带字段名或依赖字段注册顺序。
- 每次构造使用独立的字段表，options 可重复使用，不在闭包中累积或共享 Declarations 状态。
- 不注册字段的 `NewDeclarations()` 仅接受空过滤串，所有实际字段查询均返回未注册字段错误。

字段类型限定最大能力集合；未指定 WithOperators 时默认注册下表中全部支持的操作。显式白名单只能缩小集合，不能突破类型限制。

| 类型 | 等值、不等值 | 范围 | `:` | `in(...)` | `between(...)` |
| --- | --- | --- | --- | --- | --- |
| String | 支持 | 不支持 | 支持 | 支持 | 不支持 |
| Int64、Uint64、Float64 | 支持 | 支持 | 不支持 | 支持 | 支持 |
| Bool | 支持 | 不支持 | 不支持 | 支持 | 不支持 |
| DateTime | 支持 | 支持 | 不支持 | 支持 | 支持 |
| Date | 支持 | 支持 | 不支持 | 支持 | 支持 |

- 整数检查精度与溢出，不接受小数或指数形式。
- Uint64 拒绝负数。
- Float64 接受普通数字和指数形式，拒绝溢出及非有限值。
- DateTime 接受带双引号的日期时间字符串，默认按 RFC3339 解析，支持小数秒和时区偏移；后端可以为整个声明集合配置其他 Go 时间布局，例如 `time.DateTime`。它同时兼容 ISO 纯日期输入，解释为声明集合配置时区的当天零点。
- Date 接受 `YYYY-MM-DD`、RFC3339 和 time.DateTime 字符串（包括小数秒）。携带时间时完整解析后强制提取输入自身的日期，丢弃时间及偏移，校验真实日历日期及年份 `0001..9999`，解析为不带时区的 lite.Date。
- 不将字符串宽松转换为数字或布尔值。
- 未知字段、类型不匹配或不适用于字段类型的操作符均报错。
- 同一字段遵循第 2.4 节的查询方式和范围边界限制；仅范围查询允许上下界各出现一次，其他方式独占字段。

点号字段仅表示通过 DeclareIdent 精确注册的公开名称。它不隐式开放子字段，不自动遍历对象或关联查询。

首版不支持 NULL 字面量或 NULL 查询操作符。数据库列如果为 NULL，按 SQL 比较语义处理；例如 `status != "deleted"` 不会匹配 NULL。

### 5.1 字段操作类型、枚举白名单与列别名注册

```go
declarations, err := lite.NewDeclarations(
    lite.DeclareIdent("name", lite.TypeString,
        lite.WithOperators(lite.OpEq|lite.OpHasPrefix)),
    lite.DeclareIdent("age", lite.TypeInt64,
        lite.WithOperators(lite.OpGte|lite.OpLte)),
    lite.DeclareIdent("created_at", lite.TypeDateTime,
        lite.WithOperators(lite.OpBetween)),
    lite.DeclareIdent("status", lite.TypeInt64,
        lite.WithOperators(lite.OpEq|lite.OpNeq),
        lite.WithIntValues(StatusPending, StatusActive, StatusDisabled)),
    lite.DeclareStringIdent("question", lite.WithColumn("title")),
)
```

- `WithOperators(operators Operator) IdentOption` 以非零 `uint16` 位掩码显式替换该字段的默认操作集合，不与默认集合合并。
- 可注册的操作位码为 `OpEq`、`OpNeq`、`OpLt`、`OpLte`、`OpGt`、`OpGte`、`OpHas`、`OpHasPrefix`、`OpHasSuffix`、`OpIn`、`OpBetween`，并提供组合预设 `OpDiscrete`（`OpEq|OpNeq|OpIn`）、`OpCompare`（`<`、`<=`、`>`、`>=`）、`OpRange`（`OpCompare|OpBetween`），仍受上表字段类型约束。
- 省略该选项开放类型支持的全部操作；传入 `0`、未知位、重复配置 `WithOperators` 或类型不支持的操作，均在 `NewDeclarations` 构造时 fail-fast 报错。
- 非字符串字段不能注册任意一种 has 操作；多种 has 操作按位组合时在构造时拒绝。
- `WithValues(values ...any)` 及泛型辅助选项 `WithStringValues`、`WithIntValues`、`WithUintValues` 为 `TypeString`、`TypeInt64`、`TypeUint64` 字段配置非空离散枚举白名单：单次配置、去重、值类型必须匹配声明类型；启用后默认允许操作收敛为 `OpDiscrete`，显式配置范围、`between` 或 `:` 在构造时报错；查询传入白名单外的值返回 `KindValue`。
- `WithColumn(column string)` 为声明字段配置底层存储列路径（如 `"title"` 或 `"users.title"`），单次配置并在构造时校验路径合法性。解析报错（`*lite.Error.Field`）始终报告公开字段名，不泄露底层列名；解析产出的 `Condition.Column` 与匹配的 `OrderField.Column` 自动携带映射列路径供方言层使用。
- 白名单控制查询操作及 `:` 的固定匹配方式，不改变字段冲突、区间校验、类型转换或复杂度限制。未允许的合法操作返回 `KindOperator`，含字段名和原始操作的字节位置，不返回部分 Filter。
- 比较操作在识别操作符后、读取值前检查白名单；函数在识别调用名称和字段后、读取候选值或端点前检查。函数错误位置指向源函数名，比较错误位置指向源比较符。
- between 以 `OpBetween` 检查权限后再展开，不使用展开后的 `>=`、`<=` 权限代替函数权限。因此可以只开放 between 而禁止原始上下界，反之亦然，防止语法简写绕过后端限制。
- `OpBetween` 仅是查询语法与注册使用的操作标识，Filter 中仍只保存展开后的两个范围条件，GORM 无需新增转换分支。
- 解析比较时先将 `:` 映射为已注册的 OpHas、OpHasPrefix 或 OpHasSuffix，再检查对应操作权限，并将其保存到 Condition.Operator。GORM 根据操作标识生成匹配模式，不再读取独立的 MatchMode。

### 5.2 日期与日期时间兼容规则

```go
declarations, err := lite.NewDeclarations(
    lite.DeclareIdent("birthday", lite.TypeDate),
    lite.DeclareIdent("created_at", lite.TypeDateTime),
)
```

- TypeDate 和 TypeDateTime 是不同的字段类型及值表示：前者是纯日历日期，后者是具体时间点。
- DateTime 接受 Date 输入并解释为配置时区当天零点；Date 接受受支持的日期时间输入并强制降为日期，不因携带时间而报类型错误。规则统一应用于比较、in 和 between，不引入字段间比较或类型自动推断。
- Date 使用固定的 ISO 日期、RFC3339 和 time.DateTime 输入布局，不受全局 WithTimeLayout 配置影响。携带偏移的输入保留自身的年月日，不先换算到 UTC 或应用时区；进程及其他字段的时区不影响结果。
- ParseDate 完整校验输入日期及时间后生成不可变 Date 值，不对任意字符串盲目截取前十字符。非法日期、非法时间或不支持的格式仍返回 KindType（直接调用 ParseDate 时返回转换错误）。
- Date.String 返回 YYYY-MM-DD，Date.Value 以同一字符串绑定 SQL，不经过时间点或 UTC 转换；无效零值绑定报错。
- GORM 通过标准库 driver.Valuer 绑定 Date，不增加针对不同数据库的字符串拼接。数据库模型应使用 DATE 语义及一致的日期存储格式；Date 本身不作为扫描目标。
- Date 的范围端点在转换后按年、月、日比较；DateTime 的范围端点按解析后的实际时间点比较。不得将 Date 转成 UTC 时间来比较纯日期。截断后成为同一日期的双闭区间允许，空的开区间或半开区间仍拒绝；in 中转换为同一天的值不影响原始数量限制。
- DateTime 首先识别有效 ISO 纯日期并使用配置时区的零点，其余输入才按日期时间布局解析。这样相同 ISO 日期的日历含义不受自定义布局改变。
- DateTime 的纯日期识别使用严格 DateOnly 解析，不能调用已支持日期时间降级的 ParseDate，否则会丢失原日期时间输入的时分秒。Date 的转换不会改变 DateTime 的解析和时区语义。
- 日期时间字段的日期等值表示当天零点，不是全天匹配；查询全天应使用包含下界和次日排除上界。

### 5.3 可配置日期时间解析规则

通过 WithTimeLayout 一次指定声明集合内所有 TypeDateTime 字段的 Go 时间布局和解析时区：

```go
location, err := time.LoadLocation("Asia/Shanghai")
if err != nil {
    return err
}

declarations, err := lite.NewDeclarations(
    lite.WithTimeLayout(time.DateTime, location),
    lite.DeclareIdent("created_at", lite.TypeDateTime),
    lite.DeclareIdent("updated_at", lite.TypeDateTime),
)
if err != nil {
    return err
}

filter, err := declarations.Parse(`created_at >= "2026-12-08 12:30:00"`)
```

上述输入表示上海时区的 `2026-12-08 12:30:00`，对应 UTC 时间 `2026-12-08T04:30:00Z`。查询端不需要额外传递格式或时区。

配置与解析约定：

- 未配置时使用 `time.RFC3339` 布局和 `time.UTC` 解析位置，不依赖进程的 `time.Local`。
- `WithTimeLayout(layout string, location *time.Location) DeclarationOption` 作用于一个 Declarations 内全部 TypeDateTime 字段，不受字段名限制；仅包含 Date 或 String 字段、甚至没有字段时也可配置，其字段解析行为不受影响。
- 自定义配置必须提供非空布局和非 nil 时区。同一声明集合重复调用 WithTimeLayout 在构造时返回错误，即使参数相同也拒绝，不采用后项覆盖前项。
- 布局使用 Go 的参考时间格式，例如 `time.DateTime`、`time.DateOnly` 或自定义布局；不是 `yyyy-MM-dd` 风格的格式串。构造时不承诺识别所有布局书写错误，输入是否匹配由解析时确定。
- 一个 Declarations 仅使用一组日期时间布局与时区；不同声明集合独立配置，配置 option 可复用，无进程全局可变时间状态。显式配置替换默认 RFC3339 规则，不回退或猜测其他日期时间格式。ISO 纯日期始终按第 5.2 节兼容，不受此替换影响。
- 非纯日期输入使用 `time.ParseInLocation(layout, value, location)` 解析，格式接受规则、小数秒处理和夏令时行为遵循 Go 标准库。
- 无时区输入使用配置时区。布局及输入包含明确数值时区偏移时，按输入偏移解释；不替换为后端时区。首版建议使用数值偏移，避免时区缩写的歧义。
- `time.DateTime` 没有时区字段，因此必须由后端配置明确其含义，例如上海时间或 UTC。
- `time.DateOnly` 若被配置，日期表示配置时区当天的零点；不会自动扩展为全天范围。查询一天应显式使用当天零点的包含下界与次日零点的排除上界，例如 `created_at >= "2026-12-08" AND created_at < "2026-12-09"`；时间等值只表示该时间点。
- 对所有 TypeDateTime 字段的等值、不等值、范围、`between(...)` 两个端点和 `in(...)` 每个时间值统一应用此规则；TypeDate 和 TypeString 字段不受影响。
- 解析后的值保存为 UTC `time.Time`，保留解析所得的纳秒精度。时间不在 SQL 层重新解析或格式化；数据库列的时区约定及存储精度由适配器和应用配置保证。
- 输入不匹配时返回类型转换错误，包含字段名、输入位置及预期日期时间布局或 ISO 日期提示，不返回部分过滤结果。

## 6. 对外接口

接口示例：

```go
declarations, err := lite.NewDeclarations(
    lite.DeclareIdent("id", lite.TypeInt64),
    lite.DeclareIdent("name", lite.TypeString, lite.WithOperators(lite.OpHasPrefix)),
    lite.DeclareIdent("email", lite.TypeString, lite.WithOperators(lite.OpHasSuffix)),
    lite.DeclareIdent("age", lite.TypeInt64),
    lite.DeclareIdent("status", lite.TypeString, lite.WithStringValues("active", "pending")),
    lite.DeclareIdent("enabled", lite.TypeBool),
    lite.DeclareIdent("created_at", lite.TypeDateTime),
    lite.WithSortableFields("id", "created_at"),
)
if err != nil {
    return err
}

filter, err := declarations.Parse(
    `name : "ali" AND age >= 18 AND in(status, "active", "pending")`,
)
if err != nil {
    return err
}

db.Scopes(litegorm.ApplyFilter(filter)).Find(&users)
```

接口约定：

- `NewDeclarations(options ...DeclarationOption) (*Declarations, error)`：创建独立声明集，执行字段注册及全局配置（限制、时间布局、排序白名单），构造期完成全部校验。
- `DeclareIdent(field string, typ Type, options ...IdentOption) DeclarationOption`（及 `Declare<Type>Ident` 快捷函数）：声明允许查询的字段及类型，支持 `WithOperators`、`WithValues` / `With*Values`、`WithColumn`。
- `WithTimeLayout(layout string, location *time.Location) DeclarationOption`：统一配置声明集合中所有 TypeDateTime 字段的解析布局和时区。
- `WithSortableFields(fields ...string) DeclarationOption`：配置全局排序字段白名单（独立于过滤字段，非空且单次配置，自动去重）。
- 所有查询解析入口统一收口为 `*Declarations` 方法：
  - `(*Declarations).Parse(input string) (Filter, error)`：解析原始过滤串。
  - `(*Declarations).ParseFilter(req FilterRequest) (Filter, error)`：解析含 `GetFilter() string` 的请求。
  - `(*Declarations).ParseOrderBy(input string) (OrderBy, error)`：按排序白名单解析排序字符串。
  - `(*Declarations).ParsePaginationOptions(req Request) ([]ListOption, error)`：解析分页及白名单排序选项。
  - `(*Declarations).ParseListOptions(req ListRequest) ([]ListOption, error)`：一次解析过滤、分页及白名单排序选项。
- Declarations 构造后配置不变，支持并发解析。
- Filter 内部保存不可变条件；零值表示空过滤条件。
- 任意条件非法时，返回零值 Filter 和错误，不返回可执行的部分结果；调用方必须处理错误。
- 对适配器提供只读条件访问能力；返回的切片及嵌套值集合使用副本，避免调用方修改内部状态。

`lite.Filter` 与 `standard` 使用的 `filtering.Filter` 分开。首版不复用接收后者的 `standard.ListFilter`，也不增加隐式桥接。

Declarations、DeclarationOption、NewDeclarations、DeclareIdent 采用与 standard 所用上游注册机制相同的命名风格，但不依赖或接受其字段类型。lite 固定支持一组内置操作，默认开放各字段类型支持的全部操作，允许按字段显式覆盖白名单；不增加 `DeclareStandardFunctions` 或通用函数注册。

## 7. 解析实现与数据模型

使用小型 lexer 和递归下降解析器。虽然不支持嵌套，独立 lexer 仍用于正确处理字符串、转义、位置和多字符操作符。

处理流程：

```text
输入文本 → 词法分析 → 条件解析 → 类型、字段条件及区间端点校验 → 扁平 Filter
```

过滤模型只需要扁平列表：

```text
Filter
  └─ Conditions[]（固定为 AND）
       ├─ Field
       ├─ Column（可选，来自 WithColumn）
       ├─ Type
       ├─ Operator
       └─ Values[]
```

普通比较及 `:` 各有一个值，`in` 有一个或多个值。`between` 解析后展开为 `>=` 和 `<=` 两个条件，每个条件一个值。操作符使用封闭枚举，has 的匹配方式由三种操作标识区分，值使用经过校验的类型化表示。不在解析阶段预先转义或添加 SQL `%`；数据库适配器负责根据操作生成具体模式。无需通用表达式树、通配符片段、宏重写或通用函数注册机制。

时间布局及解析时区只属于 Declarations 配置；TypeDateTime 转换后保存 UTC `time.Time`，TypeDate 则保存无时区 Date，适配器无需知道原输入的布局。

解析器对输入执行线性扫描，在读取条件和列表时即检查数量限制，不先构造无界结果。

每次 Parse 调用独立维护字段条件状态表，不保存到共享 Declarations，也不跨查询复用。每个字段的状态为未使用、已被非范围条件独占，或范围状态；范围状态分别记录下界和上界的操作符、类型化值及输入位置。新条件加入前检查状态冲突，补齐上下界后检查端点有效性。

Filter 仍保留按输入顺序排列的扁平条件，双侧范围生成两个条件。适配器无需再次合并、选择更严格边界或消解条件。

`between` 在源条件位置连续生成下界和上界两个条件。先校验完整调用、字段状态、端点及数量限制，再同时提交两个条件和字段范围状态；任一步失败都不保留半个区间。错误定位使用源 token 的字节位置。

## 8. GORM 适配器

目录结构：

```text
aip/lite/
  go.mod
  go.sum
  README.md
  defaults.go
  declarations.go
  date.go
  lexer.go
  parser.go
  filter.go
  errors.go
  options.go
  pagination.go
  dialect/gorm/
    filter.go
    fields.go
    functions.go
    order.go
```

`lite` 包自身不导入 GORM、CEL 或上游 filtering 包。GORM 依赖只出现在适配器中，模块的 go.mod 仅保留适配器及测试所需依赖。standard 的上游 AIP 和 Protobuf 依赖由其独立模块维护。

适配器沿用现有包风格，提供 `ApplyFilter` 和 `WithFilterFieldMap`：

| lite 条件 | GORM 转换 |
| --- | --- |
| 等值、不等值、范围 | 对应的 clause 比较表达式 |
| `between(...)` | 已展开为 `>=`、`<=` 两个范围比较，适配器无需识别函数 |
| 字符串匹配 | `LIKE ? ESCAPE '!'`，按条件中保存的模式在首尾、末尾或开头添加 `%` |
| 集合成员 | 参数化的 `IN (...)` |
| 多条件 | `clause.And(...)` |

数据库转换约定：

- 所有值通过绑定参数传入，不拼接用户值。
- 时间值直接绑定为 `time.Time`，不依赖数据库将原始字符串隐式转换为时间。
- 字段映射按公开字段的完整名称查找，不进行前缀映射；列解析优先级为适配器 `FieldMap` > 声明期 `WithColumn` > 公开字段名，列名验证后用 GORM 标识符引用。
- 匹配模式由解析时的公开字段配置决定；列名映射不改变模式，适配器不提供覆盖模式的开关。
- 字段映射不是白名单，允许查询的字段由 DeclareIdent 注册决定。
- 空过滤条件不增加 WHERE。
- 先完成所有条件的转换，再附加 WHERE；转换失败写入 `db.Error`，不跳过错误条件。
- 转换错误可通过适配器的 `ErrInvalidQuery` 判断。

### 8.1 列表选项、分页与排序

参照 `standard` 提供 `ListOptions`、`ListOption`、`ListFilter`、`ListOrderBy`、`ListOffset`、`ListLimit`，其中 Filter 和 OrderBy 使用 lite 自身类型，不依赖上游 filtering 或 ordering 包。

- `Request` 与 standard 的分页请求接口一致，包含 `GetPage()`、`GetPageSize()`、`GetSort()`、`GetOrder()`；`ListRequest` 组合 `Request` 与 `FilterRequest`。
- `(*Declarations).ParseOrderBy` 支持逗号分隔的字段及可选小写 `asc`、`desc`（省略方向时升序），拒绝非法字段路径、重复排序字段、非法方向及不在 `WithSortableFields` 白名单中的字段，并自动填充已声明字段的 `Column` 映射；未配置 `WithSortableFields` 时仅接受空排序。错误包装 `ErrInvalidOrderBy`。
- `(*Declarations).ParsePaginationOptions` 使用 lite 自身的默认页大小、最大页大小、默认排序字段和方向；非正页码按第一页处理，非正页大小使用默认值，偏移检查 int 溢出，并对最终排序字段执行白名单校验。分页错误包装 `ErrInvalidPagination`。
- `(*Declarations).ParseListOptions` 一次完成过滤、分页与排序解析。
- GORM 提供 `ApplyOrderBy`、`WithOrderByFieldMap` 和 `FindByPage`；列解析优先级为 `FieldMap[publicField]` > `Column` > `publicField`。`FindByPage` 默认追加 `lite.DefaultSortField` 升序作为稳定排序（已有该字段时不重复追加），`ORDER BY` 仅应用于 `Find`，`Count` 在过滤后的独立会话上执行且不携带 `ORDER BY`。

```go
order, err := declarations.ParseOrderBy("created_at desc")
if err != nil {
    return err
}
total, err := litegorm.FindByPage(db.Model(&User{}), &users,
    lite.ListFilter(filter),
    lite.ListOrderBy(order),
    lite.ListOffset(0),
    lite.ListLimit(20),
)
```

## 9. 限制与错误

通过 `WithLimits(Limits)` 配置解析与参数数量限制，默认限制如下：

| 项目 | 默认值 |
| --- | --- |
| 输入长度 | 8 KiB，以字节计 |
| 条件数量 | 32 |
| 单个 in 候选值数量 | 100 |
| 整条查询的值数量 | 1000 |

`in` 的每个候选值均计入总值数量。双侧范围的上下界分别计为一个条件和一个值，不因字段相同而合并计数。`between(...)` 同样计为两个条件和两个值，展开前检查剩余配额，不能通过函数简写绕过数量限制。省略限制配置时使用默认值；显式配置要求各项为正数，不以零表示无限制。

解析错误提供可检查的类别、输入字节偏移和适用时的字段名，至少区分：

- 语法错误或不支持的语法。
- 未注册字段。
- 字段条件冲突：非范围条件重复、查询方式混用、重复下界或重复上界。
- 非法范围端点：下界大于上界，或相同端点未同时包含。
- 类型不匹配或值越界。
- 操作符不适用于字段类型。
- 字段不允许该操作（KindOperator），与类型不支持该操作的错误区分。
- 字段值不在枚举白名单中（KindValue）。
- 输入或数量超限。
- 过滤解析错误包装 `ErrInvalidFilter`；排序与分页解析错误分别包装 `ErrInvalidOrderBy` 和 `ErrInvalidPagination`。

错误不暴露为 HTTP 或 gRPC 状态，协议错误映射由调用方处理。

## 10. 验证计划

通过公开解析入口和真实数据库查询验证行为：

- 等值、范围、布尔比较及多条件 AND。
- 各类型默认全部操作注册、显式位掩码子集覆盖、零值掩码（`0`）、未知位、重复配置与类型不支持操作的构造错误。
- 原始比较、in 和 between 的白名单检查，函数名与比较符错误位置，以及拒绝操作时不产生部分过滤结果。
- between 与原始上下界分别授权，验证展开前检查防止绕过；白名单与字段匹配模式、时间规则、字段冲突及区间校验共同生效。
- 字段选项与枚举值切片复制、声明复用、不同字段权限隔离和并发构造/解析安全。
- 数字和时间的合法双侧范围、上下界顺序互换、相同端点双闭合，以及不同端点的全部开闭组合。
- 同字段等值与范围混用、重复下界、重复上界、相同条件重复、多个不等值、包含与等值混用，以及 in 与其他条件混用均报错。
- 下界大于上界、相同端点未同时包含时返回区间错误；整数极值比较不溢出，大整数不因 Float64 转换丢失精度。
- 时间端点按实际时间点比较，不同时区偏移但同一时间点的组合按相同端点规则处理；Float64 端点按解析值比较。
- 整数离散性导致无结果的合法端点组合不报错；双侧范围分别计入条件数和值数量限制。
- between 与显式双闭区间的解析值及数据库结果一致，支持数字和按字段规则解析的时间端点。
- between 的相同端点合法，反向端点非法；字符串和布尔字段、错误参数数量、非字面量参数、嵌套函数及尾随逗号均报错。
- between 与同字段任意其他条件、另一个 between 冲突，交换书写顺序仍报错。
- between 按展开后的两个条件和两个值检查限制；配额不足或校验失败不产生部分区间，错误位置指向源输入。
- 多个 in 使用同一字段时报错，单个 in 内重复候选值仍允许。
- 按完整公开字段名检测条件冲突，错误位置指向引发冲突或区间错误的条件；同一 Declarations 的不同解析调用互不影响。
- 拒绝 OR、NOT、隐式拼接、条件分组、字段间比较和尾随内容。
- 字符串中包含 AND、逗号、括号、引号、反斜杠及 Unicode。
- `*` 在等值、三种字符串匹配模式及 in 中均保持字面量语义。
- 默认包含、前缀、后缀模式及单条查询混用不同字段模式的结果。
- `%`、`_`、`!` 在三种匹配模式下的转义，以及 SQL 值参数化。
- 字符串声明的默认 OpHas、显式三种 has 操作，以及非字符串字段指定 has 操作、未知操作位、多种 has 操作混用和重复声明的构造错误。
- 模式配置只影响 `:`，等值、不等值和 in 仍执行精确匹配。
- 空匹配值在三种模式下的查询结果及 NULL 行处理。
- in 的非空要求、数量限制、类型一致性和精确匹配。
- 数字溢出、负数、浮点数、时间格式及偏移。
- 默认 RFC3339、自定义 `time.DateTime`、`time.DateOnly` 及带小数秒的时间解析。
- 无时区输入的指定时区解析、显式偏移、UTC 归一化及进程本地时区不影响结果。
- TypeDateTime 在默认及自定义布局下接受纯日期并转换为声明集合配置时区的零点；TypeDate 在比较、in、between 中接受 RFC3339 和 DateTime 输入，截断为原输入日期，丢弃时间和偏移。
- TypeDate 的正负偏移跨 UTC 日期场景、小数秒、截断后相等端点和重复 in 候选值，以及非法时间、非法日期、尾随垃圾和不支持格式的错误；DateTime 日期时间输入不被截断。
- Date 闰年、非法日期、最小最大年份、非补零格式、纯日期区间端点及零值绑定错误。
- Date 按日历比较和规范日期字符串绑定，SQLite DATE 列实际查询不因时区配置而偏移，混合使用 Date 和 DateTime 字段仍保持各自语义。
- 全局时间配置替换默认日期时间布局，不执行其他日期时间格式回退但保留 ISO 日期兼容；空布局、nil 时区及重复全局配置的错误。
- 多个 TypeDateTime 字段在比较、in 和 between 中统一使用全局布局和时区，配置顺序无关、跨声明集合互不影响、并发构造/解析安全，未配置集合继续使用 RFC3339/UTC。
- 同一时间规则应用于等值、范围及 in 全部候选值，并保持字符串字段行为不变。
- 字段注册 option 的复用、枚举值切片和排序字段列表在声明时复制且不受调用方后续修改影响、配置独立性、重复注册和非法声明校验、时间 options 顺序无关、空字段注册，以及并发解析和 Filter 不可变性。
- 字段映射、空过滤条件和转换失败时的错误传播。
- 排序字段映射、方向、分页默认值和上限、稳定排序、GORM 从 dest 推断 Model、空页总数，以及使用新查询链时各次分页结果的独立性。
- fuzz 解析入口，验证任意输入不 panic、不产生可执行的部分结果。

数据库测试首版使用 SQLite 验证实际结果；大小写规则、索引使用和其他数据库方言兼容性单独验证，不由解析器统一承诺。
