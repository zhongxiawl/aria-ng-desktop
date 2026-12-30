package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"aria-ng-desktop/internal/config"
	"aria-ng-desktop/internal/logger"
	"aria-ng-desktop/internal/rpc"
)

// Status 内核实例运行状态。
type Status string

const (
	StatusStopped  Status = "stopped"
	StatusStarting Status = "starting"
	StatusRunning  Status = "running"
	StatusError    Status = "error"
)

// Instance 描述一个已拉起（或尝试拉起）的内核实例。
type Instance struct {
	Spec          CoreSpec
	Status        Status
	Endpoint      string
	Secret        string
	Version       string
	Methods       []string
	Notifications []string

	cmd     *exec.Cmd
	coreLog *os.File
}

// Manager 负责内核子进程的拉起、健康探测、优雅停止与状态查询。
type Manager struct {
	cfg    *config.Config
	binDir string // 内置内核二进制目录（打包阶段放入）
	dl     *Downloader

	mu      sync.Mutex
	inst    *Instance
	rpcCl   *rpc.Client
	onReady func(cl *rpc.Client) // 实例就绪回调，用于重连 WS 通知订阅
}

// NewManager 创建管理器。binDir 为内置内核目录；传空则仅用用户指定路径。
func NewManager(cfg *config.Config, binDir string) *Manager {
	return &Manager{cfg: cfg, binDir: binDir, dl: NewDownloader(binDir)}
}

// SetOnReady 注册实例就绪回调：内核成功拉起后触发，用于在切换/重启后
// 重新订阅 WS 通知；旧实例的连接已在 Stop 中关闭。
func (m *Manager) SetOnReady(fn func(cl *rpc.Client)) {
	m.mu.Lock()
	m.onReady = fn
	m.mu.Unlock()
}

// Downloader 返回内核下载器。
func (m *Manager) Downloader() *Downloader { return m.dl }

// Config 返回配置引用。
func (m *Manager) Config() *config.Config { return m.cfg }

// Start 启动指定内核；若已有实例在跑，先停止再切换。
func (m *Manager) Start(ctx context.Context, id CoreID) error {
	spec, ok := Find(id)
	if !ok {
		return fmt.Errorf("未知内核: %s", id)
	}

	// 停止旧实例。
	_ = m.Stop(5 * time.Second)

	bin, err := m.resolveBin(spec)
	if err != nil {
		return err
	}

	endpoint := fmt.Sprintf("http://127.0.0.1:%d/jsonrpc", m.cfg.RpcPort)
	inst := &Instance{
		Spec:     *spec,
		Status:   StatusStarting,
		Endpoint: endpoint,
		Secret:   m.cfg.RpcSecret,
	}

	args := m.buildArgs(spec)
	cmd := exec.CommandContext(ctx, bin, args...)
	// 显式固定子进程工作目录为内核二进制所在目录，避免继承外壳启动时的
	// 不确定 CWD（快捷方式/托盘/服务），导致内核状态文件与相对路径写散。
	cmd.Dir = filepath.Dir(bin)
	// 隐藏子进程控制台窗口（Windows）；输出分流到内核日志文件。
	setProcAttr(cmd)

	coreLog, lErr := logger.OpenCoreLog(string(spec.ID))
	if lErr != nil {
		logger.App().Printf("打开内核日志失败: %v", lErr)
	} else {
		cmd.Stdout = coreLog
		cmd.Stderr = coreLog
	}
	inst.coreLog = coreLog

	logger.App().Printf("启动内核 %s: %s %v (cwd=%s)", spec.ID, bin, args, cmd.Dir)

	if err := cmd.Start(); err != nil {
		closeCoreLog(coreLog)
		inst.Status = StatusError
		m.setInstance(inst, nil)
		return fmt.Errorf("启动内核失败: %w", err)
	}
	inst.cmd = cmd

	cl := rpc.New(endpoint, m.cfg.RpcSecret)
	version, err := m.waitReady(ctx, cl)
	if err != nil {
		// 内核未就绪：强杀并回收句柄，错误写入外壳日志便于定位。
		_ = cmd.Process.Kill()
		closeCoreLog(coreLog)
		inst.Status = StatusError
		m.setInstance(inst, nil)
		logger.App().Printf("内核 %s 未就绪: %v", spec.ID, err)
		return fmt.Errorf("内核未就绪: %w", err)
	}

	inst.Version = version
	logger.App().Printf("内核 %s 就绪: 版本=%s", spec.ID, version)
	// 能力探测：方法集/通知集探测失败不阻断启动，留空由 UI 按基线能力处理。
	inst.Methods, _ = cl.ListMethods()
	inst.Notifications, _ = cl.ListNotifications()
	inst.Status = StatusRunning
	m.setInstance(inst, cl)
	m.mu.Lock()
	fn := m.onReady
	m.mu.Unlock()
	if fn != nil {
		fn(cl)
	}
	return nil
}

// Stop 优雅停止当前实例；先 RPC shutdown，超时强杀。
func (m *Manager) Stop(timeout time.Duration) error {
	m.mu.Lock()
	inst := m.inst
	cl := m.rpcCl
	m.mu.Unlock()

	if inst == nil || inst.cmd == nil {
		return nil
	}

	// 尝试优雅关闭。
	if cl != nil {
		_, _ = cl.Call("aria2.shutdown", nil)
	}

	done := make(chan struct{})
	go func() {
		_ = inst.cmd.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(timeout):
		_ = inst.cmd.Process.Kill()
	}

	closeCoreLog(inst.coreLog)
	// 关闭 RPC/WS 客户端，通知连接随 Close 退出，避免切换或停止后 goroutine 残留。
	if cl != nil {
		cl.Close()
	}

	m.mu.Lock()
	m.inst = nil
	m.rpcCl = nil
	m.mu.Unlock()
	return nil
}

// closeCoreLog 关闭内核日志句柄，容忍 nil。
func closeCoreLog(f *os.File) {
	if f != nil {
		_ = f.Close()
	}
}

// Snapshot 返回当前实例的只读副本（可能为 nil）。
func (m *Manager) Snapshot() *Instance {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.inst == nil {
		return nil
	}
	cp := *m.inst
	return &cp
}

// LocalVersion 返回某内核的已装版本：运行中优先 RPC 版本，否则解析二进制 --version。
func (m *Manager) LocalVersion(spec *CoreSpec) string {
	if inst := m.Snapshot(); inst != nil && inst.Spec.ID == spec.ID && inst.Version != "" {
		return inst.Version
	}
	return m.dl.BinaryVersion(m.dl.ResolvePath(m.cfg, spec))
}

// RPC 返回当前实例的客户端；未运行时返回 nil。
func (m *Manager) RPC() *rpc.Client {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.rpcCl
}

func (m *Manager) setInstance(inst *Instance, cl *rpc.Client) {
	m.mu.Lock()
	m.inst = inst
	m.rpcCl = cl
	m.mu.Unlock()
}

// resolveBin 解析二进制路径并校验已就位；未安装返回明确错误。
func (m *Manager) resolveBin(spec *CoreSpec) (string, error) {
	p := m.dl.ResolvePath(m.cfg, spec)
	if !m.dl.IsInstalled(m.cfg, spec) {
		return "", errors.New("内核未安装，请先在内核列表中下载或手动指定路径")
	}
	return p, nil
}

// buildArgs 组装内核命令行参数。公共 RPC 选项三内核一致；监听地址选项名
// 随内核不同（原版 --rpc-listen-addr / rust --rpc-listen-address / next 无），
// 由 spec.RpcAddrFlag 决定是否拼接，避免未知参数导致内核启动即退出。
func (m *Manager) buildArgs(spec *CoreSpec) []string {
	args := []string{
		"--enable-rpc",
		fmt.Sprintf("--rpc-listen-port=%d", m.cfg.RpcPort),
		"--rpc-listen-all=false",
		// 前端由壳内随机端口的静态服务访问内核，属跨端口同源外请求；
		// 内核只绑 loopback，此处放开 CORS 来源以便浏览器放行。
		"--rpc-allow-origin-all=true",
	}
	if spec.RpcAddrFlag != "" {
		args = append(args, fmt.Sprintf("%s=127.0.0.1", spec.RpcAddrFlag))
	}
	if m.cfg.RpcSecret != "" {
		args = append(args, fmt.Sprintf("--rpc-secret=%s", m.cfg.RpcSecret))
	}
	if m.cfg.DownloadDir != "" {
		args = append(args, fmt.Sprintf("--dir=%s", m.cfg.DownloadDir))
	}
	args = append(args, spec.DefaultArgs...)
	return args
}

// waitReady 轮询 getVersion，直到内核响应或超时。
func (m *Manager) waitReady(ctx context.Context, cl *rpc.Client) (string, error) {
	deadline := time.Now().Add(15 * time.Second)
	for {
		v, err := cl.GetVersion()
		if err == nil {
			return v.Version, nil
		}
		if time.Now().After(deadline) {
			return "", err
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
	}
}
