---
description: General Go coding standards based on Uber Go Style Guide, covering module boundaries, interfaces, concurrency, error handling, functional options, performance, and testing.
---

# Go 编码规范

本规范参考 [Uber Go Style Guide](https://github.com/uber-go/guide/blob/master/style.md) 整理，仅列出人工评审与设计阶段需重点关注的约定，`gofmt` / `go vet` / `golangci-lint` 已自动检查的格式问题不在此重复。

---

## 1. 模块边界与依赖约束

- **保持核心包与适配器解耦**：核心库仅依赖标准库或最小必要依赖，具体框架、存储或协议适配放在独立的子包/子模块中，避免依赖泄露。
- **避免 `init()` 与全局可变状态**：除 `//go:embed`、`template.Must`、`regexp.MustCompile` 等只读静态资源初始化外，不在包级使用 `init()` 或可写全局变量；需要配置的状态通过显式构造函数传入。

---

## 2. 接口、结构体与并发安全

- **编译期接口实现断言**：实现导出接口的具体类型，在文件顶部通过空白标识符做编译期校验：
  ```go
  var _ SomeInterface = (*ConcreteType)(nil)
  ```
- **不要使用指向接口的指针**：接口本身已持有底层指针，参数与字段统一传值（`SomeInterface` 而非 `*SomeInterface`）。
- **零值 `sync.Mutex` / `sync.RWMutex` 禁止嵌入导出结构体**：锁字段作为私有具名字段（如 `mu sync.RWMutex`），避免 `Lock`/`Unlock` 泄露为导出 API；访问共享切片/映射时用 `defer s.mu.Unlock()` 确保异常路径也能释放。
- **边界拷贝切片与 Map**：向外返回内部持有的切片或 Map 时返回浅拷贝（如 `slices.Clone`、`maps.Clone`），避免调用方修改污染内部状态；接收外部传入的可变集合并长期持有时同样做防御性拷贝。
- **禁止 `panic`**：库代码中除编译期静态资源校验（如 `template.Must`、`regexp.MustCompile`）外，一律通过返回 `error` 报告异常。

---

## 3. 错误处理

- **错误只处理一次**：遇到错误时要么包装返回，要么记录日志并转换，不同时既打日志又向上返回同一错误。
- **合理选择 `%w` 与 `%v`**：需要调用方用 `errors.Is` / `errors.As` 匹配底层错误时使用 `fmt.Errorf("...: %w", err)`；明确要隐藏内部细节或阻断透传时使用 `%v`。
- **资源清理不静默吞错**：关闭多个资源时，使用 `errors.Join` 合并错误，禁止用 `_ = x.Close()` 静默丢弃主路径关闭错误。
- **类型断言始终使用逗号 ok 形式**：`v, ok := x.(T)`，避免非法类型触发 runtime panic。

---

## 4. 文件声明顺序、函数选项与控制流

- **文件声明顺序**：
  - 手写 Go 文件（含测试文件）顶层声明按 `package` → `import` → `func init()` → `const` → `var` → `type` → `func` 排列，缺少某类时省略；`func init()`（仅用于确定性注册）存在时紧随 `import` 置顶声明。
  - 当文件内存在多个结构体时，按**结构体（`type`）→ 构造函数 → 该结构体方法**分组依次排列，不要穿插来自不同结构体的方法；同一结构体的方法内，导出方法（如 `service` 层的 RPC 实现，优先与对应 `.proto` 声明顺序一致）置于未导出辅助方法之前，独立无接收者的包级函数（如 DTO 转换、分组聚合辅助函数）统一置于文件末尾（接口与无方法数据模型可置于前部或紧邻所属结构体组）。
  - `const`、`var` 内按职责分组，组间空一行（如依赖注入 `ProviderSet` 与包级错误变量分开）；单项声明优先直接写 `var Name = ...` / `const Name = ...`，仅紧邻所属声明添加组说明。
- **Functional Options 模式**：可选参数超过 2 个或预期扩展的构造函数，优先采用 Functional Options（`WithXxx`）。选项参数不做 `nil` 防护，由调用方负责确保传入非 `nil` 选项（传入 `nil` 直接 panic）。
- **提早返回（减少嵌套）**：优先处理错误和边界条件并 `return` / `continue`，保持主逻辑在最左侧缩进，避免不必要的 `else`。
- **缩小变量作用域**：仅在 `if` / `switch` 分支内使用的变量，尽量声明在条件语句的初始化子句中（`if err := ...; err != nil`）。
- **避免重复提取与分散修改**：同一配置或元数据的解析逻辑收口到单一函数；不依赖容器状态的通用辅助函数放在定义其类型的文件中。
- **包名与标识符**：避免遮蔽 Go 内置标识符；导入按标准库 / 第三方库 / 本模块包空行分组。

---

## 5. 性能与字符串处理

- **预分配容器容量**：已知大致长度的切片和 Map，初始化时显式指定容量（`make([]T, 0, len(src))`、`make(map[K]V, len(src))`）。
- **优先使用 `strconv` 而非 `fmt`**：基本类型转字符串优先用 `strconv.Quote` / `strconv.Itoa` / `strconv.CanBackquote`。
- **字符串拼接**：循环内拼接使用 `strings.Builder` 并尽量 `Grow` 预估容量；原始多行或含大量引号的字面量优先用反引号（配合 `strconv.CanBackquote` 安全回退）。

---

## 6. 测试与提交规范

- **表驱动测试（Table-Driven Tests）**：多分支/多输入场景使用表驱动测试 + `t.Run(tc.name, ...)`，测试辅助函数首行调用 `t.Helper()`。
- **并发安全验证**：涉及锁、goroutine 或共享状态的包必须通过 `go test -race ./...`。
- **约定式提交（Conventional Commits）**：提交信息遵循 `<type>(<scope>): <summary>`，按功能边界分批原子提交。
