// Package shell 是桌面外壳抽象：业务层只依赖该接口，
// 具体窗口实现（Windows WebView2 / 其他平台）按 build tag 隔离。
package shell

import (
	"aria-ng-desktop/internal/bridge"
)

// RPCConfig 下发给前端的内核 RPC 连接信息。
type RPCConfig struct {
	// Endpoint 内核 JSON-RPC 地址，如 http://127.0.0.1:6800/jsonrpc。
	Endpoint string
	// Secret 鉴权令牌（明文，前端按自身规则编码存储）。
	Secret string
	// Theme 界面主题：light / dark / system。
	Theme string
}

// Frontend 描述前端静态产物位置与连接信息。
type Frontend struct {
	// DistDir 静态产物目录（index.html 所在）。
	DistDir string
	// Entry 入口文件名，默认 index.html。
	Entry string
	// BaseURL 壳内静态服务地址（如 http://127.0.0.1:port/）。
	// 非空时优先按 HTTP 加载，规避 file:// 下的 XHR/同源限制；为空则回退 file:// 本地文件。
	BaseURL string
	// RPC 内核连接信息，用于在页面加载前注入默认配置。
	RPC RPCConfig
	// Wv2DataDir WebView2 用户数据目录（便携模式：exe 同级 data/webview2）；
	// 为空时由 WebView2 使用默认位置。
	Wv2DataDir string
}

// App 桌面外壳接口。
type App interface {
	// Run 阻塞运行窗口，直到退出。
	Run(fe Frontend, b *bridge.Bridge) error
}

// New 按当前平台构造外壳实现。
func New(width, height int) App {
	return newPlatform(width, height)
}

// EnsureSingleInstance 确保单实例运行：返回 release 用于进程退出时释放；
// 若 already 为 true，说明已有实例在运行，调用方应直接退出，避免重复拉起外壳。
func EnsureSingleInstance() (release func(), already bool) {
	return ensureSingleInstance()
}
