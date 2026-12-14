# `scalar` 包设计规划文档

本文梳理 `github.com/flightzw/golego/scalar` 包的设计方案与实现规范，参考官方 [Scalar API Reference Configuration](https://scalar.com/products/api-references/configuration) 文档，并对标及改进 `github.com/bdpiprava/scalar-go@v0.13.0`。

---

## 1. 目标与定位

- **包路径**：`github.com/flightzw/golego/scalar`（归属根模块，不引入独立 `go.mod`）。
- **零外部依赖**：仅使用 Go 标准库（`encoding/json`、`html/template`、`net/url`、`net/http`、`os`、`strings`、`slices`、`maps` 等），不引入 YAML 解析库或第三方 OpenAPI 模型库。
- **对齐官方文档**：以 Scalar 官方 Universal Configuration 为准，仅使用官方推荐的 JavaScript API 渲染模式（`Scalar.createApiReference('#app', config)`），不保留旧版 `data-attribute` 模式。
- **并发安全与不可变性**：每次渲染均构造独立配置对象，对输入切片与映射进行拷贝隔离，不共享可变全局状态。
- **本期不包含范围**：不实现 Scalar JS 运行时 `methods` 与 `events`（如 `onLoaded`、`onBeforeRequest`、`generate*Slug` 等回调函数/实例方法）的配置适配；若需定制前端运行时交互，可通过 `WithCustomHeadJS` / `WithCustomBodyJS` 自行注入脚本。

---

## 2. 对比 `bdpiprava/scalar-go` 的核心改进

`bdpiprava/scalar-go@v0.13.0` 与最新 Scalar 官方配置存在多处偏差或限制，本包在设计时直接修正：

| 维度 | `bdpiprava/scalar-go@v0.13.0` 现状 | `golego/scalar` 设计方案 |
| --- | --- | --- |
| **内嵌文档处理** | 将 YAML/JSON 反序列化为不完整的 `model.Spec`，丢失顶层 `security`、`x-*`、OpenAPI 3.1 等字段 | 直接将 JSON/YAML 原始内容作为 `content` 字符串透传给 Scalar，零信息丢失且无需 YAML 依赖 |
| **相对路径 URL** | `validateURL` 强制要求 `http://` 或 `https://`，不支持 `/openapi.json` | 允许 `http://`、`https://` 及相对路径（`/openapi.json`、`./openapi.json`、`openapi.json`），拒绝危险 scheme |
| **多文档 `sources`** | 仅传 `WithMultipleSources` 时仍报缺少 `SpecURL/SpecBytes` 错误 | `WithSources` 独立作为有效文档源，不强制要求再设置单文档源 |
| **配置键名与类型** | `proxy`、`metadata`、`baseServerUrl`、`forceDarkModeState: true`、`pathRouting: "/docs"`、`authentication` 被二次序列化为 JSON 字符串 | 严格对齐官方 schema：`proxyUrl`、`metaData`、`baseServerURL`、`forceDarkModeState: "dark"\|"light"`、`pathRouting: {"basePath": "..."}`、`authentication` 序列化为 JSON 对象、OAuth2 PKCE 使用 `x-usePkce: "SHA-256"` |
| **已废弃配置** | 仅支持已废弃的 `showToolbar`、`hideDownloadButton` | 提供官方新版 `showDeveloperTools`、`documentDownloadType` |
| **新增官方能力** | 缺失 `localization`、`hideTestRequestButton`、`hideClientButton`、`hideModelNames`、`expandAll*`、`defaultOpen*`、`orderRequiredPropertiesFirst`、`favicon`、`telemetry`、`agent`、`mcp`、`pluginUrls` | 全面补齐官方配置项，并提供 `WithConfig(key, value)` 兜底扩展未来新增字段 |
| **错误处理** | `nil` option 会 panic；`WithAuthenticationOpts` 吞掉 marshal 错误；模板错误返回伪造 HTML | 显式校验 `nil` option 与非法参数，统一返回可由 `errors.Is(err, ErrInvalidConfig)` 识别的错误 |

---

## 3. 目录与文件规划

```text
scalar/
├── scalar.go                 # 入口函数 Render / RenderBytes / Handler、HTML 模板渲染与配置校验
├── options.go                # ErrInvalidConfig、DefaultCDN、Options、Option、文档源与基础选项
├── option_appearance.go      # 主题（Theme）、布局（Layout）、深色模式（DarkMode / ForceDarkModeState）、字体与自定义 CSS
├── option_display.go         # 展示与交互控制（侧边栏、搜索、模型、排序、展开、下载格式、开发者工具等）
├── option_clients.go         # HTTP 客户端常量、DefaultHTTPClient、HiddenClients（全隐藏 / 列表 / 按语言映射）
├── option_auth.go            # Authentication（PreferredSecurityScheme、SecuritySchemes、APIKey/HTTP/OAuth2）与 PersistAuth
├── option_network.go         # Servers、BaseServerURL、ProxyURL、PathRouting
├── option_metadata.go        # MetaData（Title、Description、OG 等）与 Favicon
├── option_localization.go    # Localization（Locale、Direction、Translations）
├── option_extensions.go      # Agent、MCP、PluginURLs、Telemetry 等扩展配置
├── sanitize.go               # URL 安全校验与 OverrideCSS 防护清洗
├── scalar_test.go            # 单元测试（渲染输出、JSON 契约、多文档源、安全防护、错误处理、并发安全）
└── handler/                  # 零依赖 net/http 路由注册子包（兼容 Kratos / http.ServeMux）
    ├── handler.go            # Config、UseDefaultScalarOptions、RegisterScalarDocHTTPServer
    └── handler_test.go       # 路由注册、相对路径与不可变性测试
```

---

## 4. 核心 API 与渲染流程

### 4.1 入口 API

```go
// Render 根据配置生成完整的 Scalar API Reference HTML 页面。
func Render(opts ...Option) (string, error)

// RenderBytes 生成完整的 Scalar API Reference HTML 字节切片。
func RenderBytes(opts ...Option) ([]byte, error)

// Handler 预先渲染页面并返回直接响应 HTML 的 http.Handler。
func Handler(opts ...Option) (http.Handler, error)
```

### 4.2 默认值策略

- `CDN`：`https://cdn.jsdelivr.net/npm/@scalar/api-reference`（可通过 `WithCDN` 自定义）。
- HTML `<title>` 优先级：`metaData.title` > `title` > `"API Reference"`。
- 配置对象仅序列化用户显式设置的字段，不注入多余默认值，让前端 Scalar 保持自身默认演进能力。

### 4.3 HTML 输出结构

采用官方推荐的 JavaScript API 模式：

```html
<!doctype html>
<html>
  <head>
    <title>{{.Title}}</title>
    <meta charset="utf-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1" />
    {{- if .Favicon}}
    <link rel="icon" href="{{.Favicon}}" />
    {{- end}}
    {{- if .OverrideCSS}}
    <style>{{.OverrideCSS}}</style>
    {{- end}}
    {{- if .CustomHeadJS}}
    <script>{{.CustomHeadJS}}</script>
    {{- end}}
  </head>
  <body>
    <div id="app"></div>
    <script src="{{.CDN}}"></script>
    <script>
      Scalar.createApiReference('#app', {{.ConfigJSON}})
    </script>
    {{- if .CustomBodyJS}}
    <script>{{.CustomBodyJS}}</script>
    {{- end}}
  </body>
</html>
```

### 4.4 文档源优先级与校验

支持四种专用文档源配置（以及通过 `WithConfig` 设置的 `url`/`content`/`sources`）：
1. `WithSpecURL(u string)` -> `config["url"] = u`
2. `WithSpecContent(content string)` / `WithSpecBytes(data []byte)` -> `config["content"] = content`
3. `WithSpecFile(path string)` -> 读取文件字节作为 `content`
4. `WithSources(sources ...Source)` -> `config["sources"] = sources`

校验规则：
- 至少提供一种有效文档源，否则返回 `ErrInvalidConfig`。
- 重复配置不同文档源时遵循 Go Functional Options 惯例：**后设覆盖前设**，并清理之前的文档源键，确保最终输出仅包含一种来源。
- `nil` Option 与子选项会被安全忽略，便于调用方组合条件选项。
- 枚举型选项保持开放前向兼容，仅校验非空（`!= ""`），不做封闭白名单拦截。
- `WithSources` 传入列表不能为空；每一项必须提供 `URL` 或 `Content` 之一（互斥，不可同时为空或同时非空）；若提供 `URL` 则执行资产 URL 安全校验。

---

## 5. 官方 Universal Configuration 配置项映射

### 5.1 文档源与标识

| Go Option | Scalar JSON 键 | 类型 / 说明 |
| --- | --- | --- |
| `WithSpecURL(url)` | `url` | `string`，支持 `http(s)://` 或站内相对路径 `/...` |
| `WithSpecContent(content)` / `WithSpecBytes(b)` | `content` | `string`，原样透传 JSON/YAML |
| `WithSpecFile(path)` | `content` | 读取本地文件作为 `content` |
| `WithSources(sources...)` | `sources` | `[]Source`（`Title`, `Slug`, `URL`, `Content`, `Default`） |
| `WithDocumentTitle(title)` | `title` | `string`，文档标题（区分于 `metaData.title`） |
| `WithSlug(slug)` | `slug` | `string`，文档路由 slug |

### 5.2 外观、主题与布局

| Go Option | Scalar JSON 键 | 类型 / 说明 |
| --- | --- | --- |
| `WithTheme(theme)` | `theme` | `Theme`：`default`, `alternate`, `moon`, `purple`, `solarized`, `bluePlanet`, `deepSpace`, `saturn`, `kepler`, `mars`, `laserwave`, `elysiajs`, `fastify`, `none` |
| `WithLayout(layout)` | `layout` | `Layout`：`modern` \| `classic` |
| `WithDarkMode(enabled)` | `darkMode` | `bool` |
| `WithForceDarkModeState(state)` | `forceDarkModeState` | `ColorMode`：`dark` \| `light` |
| `WithHideDarkModeToggle(hide)` | `hideDarkModeToggle` | `bool` |
| `WithDefaultFonts(enabled)` | `withDefaultFonts` | `bool` |
| `WithCustomCSS(css)` | `customCss` | `string`，写入 Scalar 配置对象 |
| `WithOverrideCSS(css)` | `<style>` 标签 | 页面级 CSS 覆盖（经过安全清洗） |

### 5.3 展示、导航与交互控制

| Go Option | Scalar JSON 键 | 类型 / 说明 |
| --- | --- | --- |
| `WithShowSidebar(show)` | `showSidebar` | `bool` |
| `WithHideSearch(hide)` | `hideSearch` | `bool` |
| `WithSearchHotKey(key)` | `searchHotKey` | `string`（如 `"k"`） |
| `WithHideModels(hide)` | `hideModels` | `bool` |
| `WithHideModelNames(hide)` | `hideModelNames` | `bool` |
| `WithHideTestRequestButton(hide)` | `hideTestRequestButton` | `bool` |
| `WithHideClientButton(hide)` | `hideClientButton` | `bool` |
| `WithShowOperationID(show)` | `showOperationId` | `bool` |
| `WithDocumentDownloadType(t)` | `documentDownloadType` | `DocumentDownloadType`：`json` \| `yaml` \| `both` \| `direct` \| `none` |
| `WithShowDeveloperTools(v)` | `showDeveloperTools` | `DeveloperToolsVisibility`：`always` \| `localhost` \| `never` |
| `WithDefaultOpenAllTags(open)` | `defaultOpenAllTags` | `bool` |
| `WithDefaultOpenFirstTag(open)` | `defaultOpenFirstTag` | `bool` |
| `WithExpandAllModelSections(expand)` | `expandAllModelSections` | `bool` |
| `WithExpandAllResponses(expand)` | `expandAllResponses` | `bool` |
| `WithTagsSorter(sorter)` | `tagsSorter` | `TagsSorter`：`alpha` |
| `WithOperationsSorter(sorter)` | `operationsSorter` | `OperationsSorter`：`alpha` \| `method` |
| `WithOperationTitleSource(src)` | `operationTitleSource` | `OperationTitleSource`：`summary` \| `path` |
| `WithOrderSchemaPropertiesBy(order)` | `orderSchemaPropertiesBy` | `SchemaPropertiesOrder`：`alpha` \| `preserve` |
| `WithOrderRequiredPropertiesFirst(first)` | `orderRequiredPropertiesFirst` | `bool` |
| `WithIsLoading(loading)` | `isLoading` | `bool` |

### 5.4 HTTP 客户端代码生成

| Go Option | Scalar JSON 键 | 类型 / 说明 |
| --- | --- | --- |
| `WithDefaultHTTPClient(targetKey, clientKey)` | `defaultHttpClient` | `HTTPClientConfig{TargetKey, ClientKey}` |
| `WithHideAllClients()` | `hiddenClients` | `true` |
| `WithHiddenClients(clients...)` | `hiddenClients` | `[]string` |
| `WithHiddenClientsByTarget(targets)` | `hiddenClients` | `map[string]any` |

### 5.5 认证配置

| Go Option | Scalar JSON 键 | 类型 / 说明 |
| --- | --- | --- |
| `WithAuthentication(opts...)` | `authentication` | JSON 对象，支持多次调用合并；含 `WithPreferredSecurityScheme`、`WithSecurityScheme`、`APIKeyScheme`、`BearerScheme`、`BasicScheme`、`OAuth2Scheme` |
| `WithPersistAuth(persist)` | `persistAuth` | `bool` |

### 5.6 服务器、代理与路由

| Go Option | Scalar JSON 键 | 类型 / 说明 |
| --- | --- | --- |
| `WithServers(servers...)` | `servers` | `[]Server`（`URL`, `Description`, `Variables`） |
| `WithBaseServerURL(url)` | `baseServerURL` | `string` |
| `WithProxyURL(url)` | `proxyUrl` | `string` |
| `WithPathRouting(basePath)` | `pathRouting` | `PathRouting{BasePath: basePath}` |

### 5.7 本地化（Localization）

| Go Option | Scalar JSON 键 | 类型 / 说明 |
| --- | --- | --- |
| `WithLocalization(cfg)` / `WithLocale(locale)` | `localization` | `Localization{Locale, Direction, Translations}` |

### 5.8 元数据、页面与扩展

| Go Option | Scalar JSON 键 | 类型 / 说明 |
| --- | --- | --- |
| `WithMetaData(opts...)` | `metaData` | `MetaData`（`WithTitle`, `WithDescription`, `WithOGTitle`, `WithOGDescription`, `WithOGImage`, `WithMetaKeyValue`） |
| `WithFavicon(url)` | `favicon` + `<link>` | `string`（校验安全 URL） |
| `WithTelemetry(enabled)` | `telemetry` | `bool` |
| `WithAgent(cfg)` | `agent` | `AgentConfig{Key, Disabled}` |
| `WithMCP(cfg)` | `mcp` | `MCPConfig{Name, URL, Disabled}` |
| `WithPluginURLs(urls...)` | `pluginUrls` | `[]string`（每项校验安全 URL） |
| `WithCDN(url)` | `<script src>` | `string` |
| `WithCustomHeadJS(js)` / `WithCustomBodyJS(js)` | `<script>` | 页面自定义脚本注入点 |
| `WithConfig(key, value)` | `config[key]` | 通用兜底方法，兼容 Scalar 未来新增配置项 |

---

## 6. 安全与校验设计

1. **资产边界 URL 校验**：
   - 收敛校验到真正进入 HTML 属性或由前端直接拉取的字段：`CDN`、`SpecURL`、`Sources[].URL` 与 `Favicon`。
   - 允许 `http://`、`https://` 绝对 URL 与相对路径（如 `/openapi.json`、`./openapi.json`），拒绝控制字符、`javascript:`、`vbscript:`、`file:` 等危险协议及协议相对 URL（`//...`）。
   - `Favicon` 额外放行安全图片 `data:image/*`（`svg+xml`、`png`、`x-icon`、`vnd.microsoft.icon`、`webp`、`gif`、`jpeg`），同时继续拒绝 `data:text/html` 等非图片类型。
   - 仅序列化到 JSON 配置对象的 `proxyUrl`、`baseServerURL`、`servers[].url`、`mcp.url`、`pluginUrls` 不再做过度路径或协议拦截，直接兼容 `//...` 与 `{variable}` 模板写法。
2. **`<script>` 内 JSON 嵌入安全**：
   - 使用标准库 `encoding/json.Marshal`（默认启用 HTML 转义），将 `<`、`>`、`&`、`\u2028`、`\u2029` 转义为 `\uXXXX`，防止通过 `content` 或配置项闭合 `</script>` 引发 XSS。
3. **HTML 模板与 CSS 安全**：
   - `Title`、`CDN`、`Favicon` 由 `html/template` 自动上下文转义。
   - `OverrideCSS` 在注入 `<style>` 前循环剥离 `</style>` 闭合标签（防止嵌套构造逃逸），不误伤 `@import`、属性选择器或 `url(data:image/...)` 等合法 CSS。
4. **并发与不可变性**：
   - 每次 `Render` 均创建独立 `Options` 与配置映射；对外传入的切片与映射做深/浅拷贝，防止渲染前后的外部修改引发竞争或副作用。

---

## 7. 验证命令

```bash
GOWORK=off go -C scalar test -race ./...
GOWORK=off go test ./...
```
