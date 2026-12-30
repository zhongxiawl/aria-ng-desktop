// Package bridge 是前端与业务层之间的进程内消息桥。
// 前端经外壳 postMessage 发来请求，按方法名路由到业务 handler；
// 业务事件经 Emitter 推回前端。不监听网络端口、不使用令牌。
package bridge

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
)

// Handler 处理一条前端请求。req 为前端原始参数体（可为 nil）。
type Handler func(ctx context.Context, req json.RawMessage) (json.RawMessage, error)

// Bridge 维护方法路由与事件推送。
type Bridge struct {
	mu       sync.Mutex
	handlers map[string]Handler

	// Emitter 由外壳层注入：把事件推回前端。
	Emitter func(event string, payload any)
}

// New 创建消息桥。
func New() *Bridge {
	return &Bridge{handlers: map[string]Handler{}}
}

// Register 注册一个前端可调用方法。
func (b *Bridge) Register(method string, h Handler) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.handlers[method] = h
}

// Dispatch 路由一条前端请求；未注册方法返回错误。
func (b *Bridge) Dispatch(ctx context.Context, method string, req json.RawMessage) (json.RawMessage, error) {
	b.mu.Lock()
	h, ok := b.handlers[method]
	b.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("未注册的桥方法: %s", method)
	}
	return h(ctx, req)
}

// Emit 向前端推送事件；未注入 Emitter 时静默丢弃。
func (b *Bridge) Emit(event string, payload any) {
	if b.Emitter != nil {
		b.Emitter(event, payload)
	}
}
