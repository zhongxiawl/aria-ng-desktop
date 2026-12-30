// Package rpc 实现 aria2 兼容的 JSON-RPC 客户端（HTTP + WebSocket 通知）。
// 仅使用三内核共有的方法集，对返回字段做宽容解析。
package rpc

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// Client 是对单个内核 RPC 端点的客户端封装。
type Client struct {
	endpoint string // 例如 http://127.0.0.1:6800/jsonrpc
	secret   string
	hc       *http.Client

	mu     sync.Mutex
	nextID int
	wsConn *websocket.Conn
}

// New 创建客户端。endpoint 为 JSON-RPC HTTP 地址；secret 为空表示不鉴权。
func New(endpoint, secret string) *Client {
	return &Client{
		endpoint: endpoint,
		secret:   secret,
		hc: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

// Endpoint 返回 HTTP JSON-RPC 地址。
func (c *Client) Endpoint() string { return c.endpoint }

// Close 释放底层 WebSocket 通知连接；HTTP 为短连接无需回收。
// 重复调用安全，未建立 WS 时为 no-op。
func (c *Client) Close() {
	c.mu.Lock()
	conn := c.wsConn
	c.wsConn = nil
	c.mu.Unlock()
	if conn != nil {
		_ = conn.Close()
	}
}

// rpcRequest JSON-RPC 2.0 请求体。
type rpcRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int    `json:"id"`
	Method  string `json:"method"`
	Params  []any  `json:"params"`
}

// RPCError 内核返回的错误对象。
type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *RPCError) Error() string {
	return fmt.Sprintf("rpc %d: %s", e.Code, e.Message)
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      int             `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *RPCError       `json:"error"`
}

// Call 发起一次 JSON-RPC 调用。除 system.* 外，自动把 token 作为首参数注入。
func (c *Client) Call(method string, params []any) (json.RawMessage, error) {
	// 无参数时序列化为空数组 [] 而非 null：部分内核（如 rust 版）对 params=null
	// 返回 -32602 Invalid params。
	if params == nil {
		params = []any{}
	}
	body := rpcRequest{
		JSONRPC: "2.0",
		Method:  method,
		Params:  c.withAuth(method, params),
	}

	c.mu.Lock()
	c.nextID++
	body.ID = c.nextID
	c.mu.Unlock()

	buf, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}

	resp, err := c.hc.Post(c.endpoint, "application/json", bytes.NewReader(buf))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var out rpcResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	if out.Error != nil {
		return nil, out.Error
	}
	return out.Result, nil
}

// withAuth 按 aria2 约定注入 token 首参数；system.* 系统方法不鉴权。
func (c *Client) withAuth(method string, params []any) []any {
	if strings.HasPrefix(method, "system.") || c.secret == "" {
		return params
	}
	out := make([]any, 0, len(params)+1)
	out = append(out, "token:"+c.secret)
	out = append(out, params...)
	return out
}

// VersionInfo aria2.getVersion 返回结构。
type VersionInfo struct {
	Version         string   `json:"version"`
	EnabledFeatures []string `json:"enabledFeatures"`
}

// GetVersion 探测内核版本，常用于就绪健康检查。
func (c *Client) GetVersion() (VersionInfo, error) {
	raw, err := c.Call("aria2.getVersion", nil)
	if err != nil {
		return VersionInfo{}, err
	}
	var v VersionInfo
	if err := json.Unmarshal(raw, &v); err != nil {
		return VersionInfo{}, err
	}
	return v, nil
}

// MulticallCall system.multicall 的单条调用。
type MulticallCall struct {
	MethodName string `json:"methodName"`
	Params     []any  `json:"params"`
}

// Multicall 批量调用，减少往返。
// aria2 约定：system.multicall 外层为 system.* 方法、不在外层注入 token；
// 但每个子调用的 params 需各自把 token 作为首参数，这里按鉴权约定补齐。
func (c *Client) Multicall(calls []MulticallCall) (json.RawMessage, error) {
	c.fillMulticallTokens(calls)
	return c.Call("system.multicall", []any{calls})
}

// fillMulticallTokens 为每个子调用 params 补齐首参 token（无 secret 时不处理）。
func (c *Client) fillMulticallTokens(calls []MulticallCall) {
	if c.secret == "" {
		return
	}
	for i := range calls {
		calls[i].Params = append([]any{"token:" + c.secret}, calls[i].Params...)
	}
}

// ListMethods 调 system.listMethods 返回内核当前可用方法集。
// 不同内核/特性包方法集不同，UI 据此灰度开放功能。
func (c *Client) ListMethods() ([]string, error) {
	raw, err := c.Call("system.listMethods", nil)
	if err != nil {
		return nil, err
	}
	var methods []string
	if err := json.Unmarshal(raw, &methods); err != nil {
		return nil, err
	}
	return methods, nil
}

// ListNotifications 调 system.listNotifications 返回可用通知事件集。
func (c *Client) ListNotifications() ([]string, error) {
	raw, err := c.Call("system.listNotifications", nil)
	if err != nil {
		return nil, err
	}
	var notifications []string
	if err := json.Unmarshal(raw, &notifications); err != nil {
		return nil, err
	}
	return notifications, nil
}
