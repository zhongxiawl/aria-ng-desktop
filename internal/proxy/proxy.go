// Package proxy 是可选的本地 RPC 代理：前端连代理端口，代理转发到当前内核。
// 本期默认前端直连内核（见 core.Manager 下发的 endpoint）；
// 代理用于后续统一鉴权、切换内核时前端无感知、以及 WS 事件聚合。
package proxy

import (
	"bytes"
	"io"
	"net/http"
	"sync"
	"time"
)

// upstreamTimeout 上游不可达或卡死时的转发上限，避免请求 goroutine 长期挂起。
const upstreamTimeout = 15 * time.Second

// Proxy 把本地 HTTP JSON-RPC 请求转发到目标内核。
type Proxy struct {
	mu     sync.Mutex
	target string
	hc     *http.Client
}

// New 创建代理；target 为内核 JSON-RPC 地址。
func New(target string) *Proxy {
	return &Proxy{target: target, hc: &http.Client{Timeout: upstreamTimeout}}
}

// SetTarget 切换转发目标（切换内核时调用）。
func (p *Proxy) SetTarget(target string) {
	p.mu.Lock()
	p.target = target
	p.mu.Unlock()
}

// Handler 返回 HTTP 处理入口。
func (p *Proxy) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		target := p.target
		p.mu.Unlock()

		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "read body", http.StatusBadRequest)
			return
		}

		resp, err := p.hc.Post(target, "application/json", bytes.NewReader(body))
		if err != nil {
			http.Error(w, "upstream: "+err.Error(), http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()

		// 沿用上游响应类型与状态码；上游未给 Content-Type 时回退 JSON。
		if ct := resp.Header.Get("Content-Type"); ct != "" {
			w.Header().Set("Content-Type", ct)
		} else {
			w.Header().Set("Content-Type", "application/json")
		}
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
	})
}
