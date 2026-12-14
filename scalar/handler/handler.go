package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	scalargo "github.com/flightzw/golego/scalar"
)

// ThemeHalloween selects Scalar's Halloween theme preset.
const ThemeHalloween = scalargo.Theme("halloween")

// Server registers HTTP handlers by route path (compatible with *http.ServeMux and Kratos HTTP servers).
type Server interface {
	HandleFunc(path string, h http.HandlerFunc)
}

// Config configures Scalar API Reference page and OpenAPI specification routing.
type Config struct {
	Port     string // 可选的 HTTP 端口（1-65535），仅用于在启动日志中格式化 localhost 地址；不会配置服务监听
	Docs     []byte // OpenAPI 规范内容
	Path     string // Scalar 文档页面的路由路径
	SpecPath string // 返回原始 Docs 的本地路由；SpecURL 为空时必填
	SpecURL  string // 规范 URL（绝对 HTTP(S) 地址或相对路径）；默认值为 SpecPath
}

// UseDefaultScalarOptions returns recommended default Scalar options with the given page title.
func UseDefaultScalarOptions(title string) []scalargo.Option {
	return []scalargo.Option{
		scalargo.WithShowDeveloperTools(scalargo.DeveloperToolsLocalhost),
		scalargo.WithOrderSchemaPropertiesBy(scalargo.SchemaPropertiesOrderPreserve),
		scalargo.WithMetaData(scalargo.WithTitle(title)),
		scalargo.WithLocale(scalargo.LocaleZhCN),
	}
}

// RegisterScalarDocHTTPServer 会在注册路由前校验配置并生成文档页面。
// 调用方应在服务启动时处理返回的错误。
// Server 接口无法检查已有路由；调用方需确保路由路径未被占用。
func RegisterScalarDocHTTPServer(s Server, cfg Config, opts ...scalargo.Option) error {
	if s == nil {
		return fmt.Errorf("scalar: server is nil")
	}
	logPrefix := ""
	if cfg.Port != "" {
		port, err := strconv.ParseUint(cfg.Port, 10, 16)
		if err != nil || port == 0 {
			return fmt.Errorf("scalar: port must be an integer between 1 and 65535")
		}
		logPrefix = "http://localhost:" + strconv.FormatUint(port, 10)
	}
	if err := validatePath(cfg.Path); err != nil {
		return fmt.Errorf("scalar: invalid page path: %w", err)
	}
	if cfg.SpecPath != "" {
		if err := validatePath(cfg.SpecPath); err != nil {
			return fmt.Errorf("scalar: invalid spec path: %w", err)
		}
		if cfg.SpecPath == cfg.Path {
			return fmt.Errorf("scalar: page and spec paths must differ")
		}
	}
	if cfg.SpecURL != "" {
		if u, err := url.Parse(cfg.SpecURL); err == nil && u.User != nil {
			return fmt.Errorf("scalar: spec URL must not contain credentials")
		}
	}
	if (cfg.SpecURL == "" || cfg.SpecPath != "") && len(bytes.TrimSpace(cfg.Docs)) == 0 {
		return fmt.Errorf("scalar: docs must not be empty")
	}
	specURL := cfg.SpecURL
	if specURL == "" {
		if cfg.SpecPath == "" {
			return fmt.Errorf("scalar: spec path is required when spec URL is empty")
		}
		specURL = cfg.SpecPath
	}
	// 配置决定规范来源，同时保留其他 scalar 选项。
	renderOpts := append([]scalargo.Option(nil), opts...)
	renderOpts = append(renderOpts, scalargo.WithSpecURL(specURL))
	pageHandler, err := scalargo.Handler(renderOpts...)
	if err != nil {
		return fmt.Errorf("scalar: render page: %w", err)
	}
	if cfg.SpecPath != "" {
		docs := bytes.Clone(cfg.Docs)
		contentType := "application/yaml; charset=utf-8"
		if json.Valid(docs) {
			contentType = "application/json; charset=utf-8"
		}
		s.HandleFunc(cfg.SpecPath, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", contentType)
			_, _ = w.Write(docs)
		})
		log.Printf("registering openapi spec addr: '%s%s'", logPrefix, cfg.SpecPath)
	}
	s.HandleFunc(cfg.Path, pageHandler.ServeHTTP)
	log.Printf("registering api-reference addr: '%s%s'", logPrefix, cfg.Path)
	return nil
}

func validatePath(path string) error {
	u, err := url.ParseRequestURI(path)
	if err != nil || !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") || u == nil || u.Path != path || strings.ContainsAny(path, "?#{}\\ \t\r\n") {
		return fmt.Errorf("expected an absolute literal URL path without query or fragment")
	}
	return nil
}
