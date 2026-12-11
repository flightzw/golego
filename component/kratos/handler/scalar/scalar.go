package scalar

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	scalargo "github.com/bdpiprava/scalar-go"
)

const ThemeHalloween = scalargo.Theme("halloween")

type Server interface {
	HandleFunc(path string, h http.HandlerFunc)
}

type Config struct {
	Port     string // 必填的 HTTP 端口（1-65535），用于生成 localhost 地址；不会配置服务监听
	Docs     []byte // OpenAPI 规范内容
	Path     string // Scalar 文档页面的路由路径
	SpecPath string // 返回原始 Docs 的本地路由；SpecURL 为空时必填
	SpecURL  string // 规范的绝对 HTTP(S) 地址；默认值为 http://localhost:<Port><SpecPath>
}

func WithLocalization(lang string) scalargo.Option {
	return func(o *scalargo.Options) {
		if o.Configurations == nil {
			o.Configurations = make(map[string]any)
		}
		o.Configurations["localization"] = map[string]any{"locale": lang}
	}
}

func UseDefaultScalarOptions(title string) []scalargo.Option {
	return []scalargo.Option{
		scalargo.WithShowToolbar(scalargo.ShowToolbarLocalhost),
		scalargo.WithOrderSchemaPropertiesBy(scalargo.SchemaPropertiesOrderPreserve),
		scalargo.WithMetaDataOpts(scalargo.WithTitle(title)),
		WithLocalization("zh-CN"),
	}
}

// RegisterScalarDocHTTPServer 会在注册路由前校验配置并生成文档页面。
// 调用方应在服务启动时处理返回的错误。
// Server 接口无法检查已有路由；调用方需确保路由路径未被占用。
func RegisterScalarDocHTTPServer(s Server, cfg Config, opts ...scalargo.Option) error {
	if s == nil {
		return fmt.Errorf("scalar: server is nil")
	}
	port, err := strconv.ParseUint(cfg.Port, 10, 16)
	if err != nil || port == 0 {
		return fmt.Errorf("scalar: port must be an integer between 1 and 65535")
	}
	localAddr := "http://localhost:" + strconv.FormatUint(port, 10)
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
		u, err := url.Parse(cfg.SpecURL)
		if err != nil {
			return fmt.Errorf("scalar: invalid spec URL: %w", err)
		}
		if (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.Opaque != "" {
			return fmt.Errorf("scalar: spec URL must be an absolute HTTP(S) URL without credentials; local paths are unsupported by scalar-go")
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
		specURL = localAddr + cfg.SpecPath
	}
	renderOpts := append([]scalargo.Option(nil), opts...)
	for _, opt := range renderOpts {
		if opt == nil {
			return fmt.Errorf("scalar: nil option")
		}
	}
	// 配置决定规范来源，同时保留其他 scalar-go 选项。
	renderOpts = append(renderOpts, func(o *scalargo.Options) {
		o.SpecURL = specURL
		o.SpecBytes = nil
		o.SpecDirectory = ""
	})
	html, err := scalargo.NewV2(renderOpts...)
	if err != nil {
		return fmt.Errorf("scalar: render page: %w", err)
	}
	if cfg.SpecPath != "" {
		docs := bytes.Clone(cfg.Docs)
		contentType := "application/yaml; charset=utf-8"
		if json.Valid(docs) {
			contentType = "application/json; charset=utf-8"
		}
		s.HandleFunc(cfg.SpecPath, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", contentType)
			_, _ = w.Write(docs)
		})
		log.Printf("registering openapi spec addr: %s%s", localAddr, cfg.SpecPath)
	}
	s.HandleFunc(cfg.Path, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, html)
	})
	log.Printf("registering scalar api-reference addr: %s%s", localAddr, cfg.Path)
	return nil
}

func validatePath(path string) error {
	u, err := url.ParseRequestURI(path)
	if err != nil || !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") || u == nil || u.Path != path || strings.ContainsAny(path, "?#{}\\ \t\r\n") {
		return fmt.Errorf("expected an absolute literal URL path without query or fragment")
	}
	return nil
}
