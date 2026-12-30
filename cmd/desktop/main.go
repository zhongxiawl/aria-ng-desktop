// desktop 程序入口：加载配置 -> 拉起内核 -> 接线消息桥 -> 打开外壳窗口。
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"aria-ng-desktop/internal/bridge"
	"aria-ng-desktop/internal/config"
	"aria-ng-desktop/internal/core"
	"aria-ng-desktop/internal/logger"
	"aria-ng-desktop/internal/proxy"
	"aria-ng-desktop/internal/rpc"
	"aria-ng-desktop/internal/shell"
	"aria-ng-desktop/internal/webserver"
)

// Version 构建时经 ldflags -X 注入；默认 dev。
var Version = "dev"

func main() {
	// 单实例：已有外壳在运行时，激活已有窗口并直接退出，避免重复拉起多份外壳与内核。
	releaseSingle, already := shell.EnsureSingleInstance()
	defer releaseSingle()
	if already {
		os.Exit(0)
	}

	// 便携布局：bin/ web/ data/ logs/ 均锚定 exe 同级，避免从其他工作目录
	// （快捷方式/托盘）启动时按 CWD 解析导致找不到产物或写散到系统目录。
	exeDir := ""
	if exe, err := os.Executable(); err == nil {
		exeDir = filepath.Dir(exe)
	}
	dataDir := filepath.Join(exeDir, "data")
	logsDir := filepath.Join(exeDir, "logs")
	config.SetDataDir(dataDir)

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}

	if err := logger.Init(logsDir); err != nil {
		log.Fatalf("初始化日志失败: %v", err)
	}
	defer logger.Close()

	// 默认下载目录锚定 exe 同级 downloads/，避免下载物散落到内核二进制所在 cwd；
	// 用户在配置中显式指定的 DownloadDir 优先；相对路径锚定 exeDir 转绝对，
	// 避免内核按自身 cwd 解析导致落点随启动方式漂移。
	if exeDir == "" {
		exeDir, _ = os.Getwd()
	}
	switch d := cfg.DownloadDir; {
	case d == "":
		cfg.DownloadDir = filepath.Join(exeDir, "downloads")
	case !filepath.IsAbs(d):
		cfg.DownloadDir = filepath.Join(exeDir, d)
	}
	if err := os.MkdirAll(cfg.DownloadDir, 0o755); err != nil {
		logger.App().Printf("创建下载目录失败: %v", err)
	}

	binDir := filepath.Join(exeDir, "bin")
	webDir := filepath.Join(exeDir, "web")

	// 壳内静态服务托管前端产物，规避 file:// 下 XHR/同源限制。
	ws, err := webserver.New(webDir)
	if err != nil {
		logger.App().Fatalf("静态服务启动失败: %v", err)
	}
	// 关闭静态服务时给 5 秒优雅收尾，避免无超时 ctx 一直阻塞。
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelShutdown()
	defer ws.Close(shutdownCtx)

	mgr := core.NewManager(cfg, binDir)
	// 外壳退出（窗口关闭）后优雅回收内核子进程，避免残留孤儿进程。
	// 必须在 main 返回路径上执行，故不使用会 os.Exit 的 Fatalf 跳过 defer。
	defer mgr.Stop(5 * time.Second)

	// 本地兼容代理：把壳内随机端口上的 /rpc、/jsonrpc 统一转发到当前内核；
	// 切换内核时随就绪回调更新目标。前端默认仍直连内核，此处供老脚本/备用入口。
	px := proxy.New(fmt.Sprintf("http://127.0.0.1:%d/jsonrpc", cfg.RpcPort))
	ws.HandleRPC(px.Handler())

	b := bridge.New()
	registerHandlers(b, mgr, cfg)

	ctx := context.Background()
	// WS 通知订阅：实例就绪（首次拉起或切换内核成功）后重连；旧实例的
	// 连接已由 Manager.Stop 关闭，不会残留 goroutine。同时同步代理转发目标。
	subscribe := func(cl *rpc.Client) {
		if cl == nil {
			return
		}
		px.SetTarget(cl.Endpoint())
		go func() {
			_ = cl.ListenNotifications(ctx, func(event string, payload json.RawMessage) {
				b.Emit(event, payload)
			})
		}()
	}
	mgr.SetOnReady(subscribe)

	if err := mgr.Start(ctx, core.CoreID(cfg.SelectedCore)); err != nil {
		// 内核未就绪不阻断窗口启动，前端可在设置里切换/下载。
		logger.App().Printf("内核启动告警: %v", err)
	}

	app := shell.New(cfg.Window.Width, cfg.Window.Height)
	// 默认 RPC 配置取自配置文件（端口/密钥），即使内核尚未拉起也先注入正确凭据；
	// 若已有运行实例，再用实例实际地址/密钥覆盖。
	fe := shell.Frontend{
		DistDir:    webDir,
		Entry:      "index.html",
		BaseURL:    ws.BaseURL(),
		Wv2DataDir: filepath.Join(dataDir, "webview2"),
		RPC: shell.RPCConfig{
			Endpoint: fmt.Sprintf("http://127.0.0.1:%d/jsonrpc", cfg.RpcPort),
			Secret:   cfg.RpcSecret,
			Theme:    cfg.Theme,
		},
	}
	if inst := mgr.Snapshot(); inst != nil {
		fe.RPC.Endpoint = inst.Endpoint
		fe.RPC.Secret = inst.Secret
		px.SetTarget(inst.Endpoint)
	}
	if err := app.Run(fe, b); err != nil {
		// 普通记录而非 Fatalf：让上方 defer 在内核回收后再退出。
		logger.App().Printf("外壳退出: %v", err)
	}
}
