// Package webserver 在壳内起一个仅监听 127.0.0.1 的静态 HTTP 服务，
// 托管前端产物。相比 file:// 直开，HTTP 同源环境下 XHR 模板/语言包、
// localStorage 与消息桥行为都不受 Chromium file 协议限制。
package webserver

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// Server 本地静态服务实例。
type Server struct {
	addr   string
	mux    *http.ServeMux
	server *http.Server
}

// New 监听 127.0.0.1 随机端口并启动静态服务，返回实例。
// dir 为前端静态产物目录（index.html 所在）；目录或入口缺失时返回明确错误，
// 避免运行期只得到一个白屏 404 而难以定位。
func New(dir string) (*Server, error) {
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return nil, fmt.Errorf("前端静态产物目录不存在: %s", dir)
	}
	if _, err := os.Stat(filepath.Join(dir, "index.html")); err != nil {
		return nil, fmt.Errorf("前端入口 index.html 缺失: %s", filepath.Join(dir, "index.html"))
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}

	s := &Server{addr: ln.Addr().String()}
	s.mux = http.NewServeMux()
	// FileServer 按目录映射静态文件；前端为 hash 路由，深链不经过服务器。
	s.mux.Handle("/", http.FileServer(http.Dir(dir)))
	s.server = &http.Server{Handler: s.mux}

	go func() { _ = s.server.Serve(ln) }()
	return s, nil
}

// HandleRPC 把兼容 RPC 路径（/rpc、/jsonrpc）注册到转发处理器，供老脚本经壳内
// 本地地址统一访问；其余路径仍走静态文件。handler 由调用方（proxy）维护目标。
func (s *Server) HandleRPC(h http.Handler) {
	s.mux.Handle("/rpc", h)
	s.mux.Handle("/jsonrpc", h)
}

// BaseURL 返回前端入口可访问的根地址（带尾部斜杠）。
func (s *Server) BaseURL() string {
	return "http://" + s.addr + "/"
}

// EntryURL 拼接入口页面地址。
func (s *Server) EntryURL(entry string) string {
	return s.BaseURL() + strings.TrimPrefix(entry, "/")
}

// Close 关闭静态服务。
func (s *Server) Close(ctx context.Context) error {
	if s.server == nil {
		return nil
	}
	return s.server.Shutdown(ctx)
}
