// Package logger 负责外壳与内核子进程的日志落盘。
//
// Windowsgui 子系统下进程没有可用控制台，stdout/stderr 不可依赖，
// 因此所有日志写入 exe 同级 logs/ 目录：外壳日志 app.log，
// 各内核子进程标准输出按内核 ID 分文件 core-<id>.log。
package logger

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sync"
)

const (
	// maxAppLogSize 外壳日志单文件上限，超出后截断重开（避免无限增长）。
	maxAppLogSize = 2 * 1024 * 1024
	// maxCoreLogSize 单个内核日志上限。
	maxCoreLogSize = 4 * 1024 * 1024
)

var (
	mu      sync.Mutex
	appFile *os.File
	appLog  *log.Logger
	logsDir string
)

// Init 初始化外壳日志，dir 为日志目录（exe 同级 logs/）。重复调用安全。
func Init(dir string) error {
	mu.Lock()
	defer mu.Unlock()

	logsDir = dir
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	p := filepath.Join(dir, "app.log")
	f, err := openLogFile(p, maxAppLogSize)
	if err != nil {
		return err
	}
	appFile = f

	// 同时输出到 stderr；windowsgui 下 stderr 句柄无效，写会返回错误。
	// 注意 io.MultiWriter 顺序调用，任一 writer 出错即中断后续 writer，
	// 因此必须把 stderr 包成忽略错误的容错 writer，否则文件句柄永远不会被写入。
	stderr := io.Writer(ignoreErrWriter{w: os.Stderr})
	appLog = log.New(io.MultiWriter(stderr, f), "[aria-ng] ", log.LstdFlags|log.Lmsgprefix)
	return nil
}

// ignoreErrWriter 包裹底层 writer，吞掉写错误并始终返回完整写入长度，
// 避免 io.MultiWriter 因首个 writer 失败而中断后续文件落盘。
type ignoreErrWriter struct {
	w io.Writer
}

func (ig ignoreErrWriter) Write(p []byte) (int, error) {
	_, _ = ig.w.Write(p)
	return len(p), nil
}

// App 返回外壳日志记录器；未 Init 时退回标准日志。
func App() *log.Logger {
	mu.Lock()
	defer mu.Unlock()
	if appLog != nil {
		return appLog
	}
	return log.Default()
}

// OpenCoreLog 打开某内核的标准输出/错误日志（append），返回文件句柄。
// 调用方在停止内核后关闭该句柄。
func OpenCoreLog(id string) (*os.File, error) {
	mu.Lock()
	defer mu.Unlock()
	if logsDir == "" {
		if err := os.MkdirAll("logs", 0o755); err != nil {
			return nil, err
		}
		logsDir = "logs"
	}
	name := "core-" + sanitize(id) + ".log"
	p := filepath.Join(logsDir, name)
	return openLogFile(p, maxCoreLogSize)
}

// openLogFile 以追加方式打开日志，超限时截断。
func openLogFile(p string, maxSize int64) (*os.File, error) {
	st, err := os.Stat(p)
	if err == nil && st.Size() >= maxSize {
		// 超限：截断重开，保留一段新近上下文。
		f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			return nil, err
		}
		return f, nil
	}
	return os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
}

// sanitize 去掉日志文件名中的路径分隔符与非法字符。
func sanitize(id string) string {
	out := make([]rune, 0, len(id))
	for _, r := range id {
		switch r {
		case '/', '\\', ':', '.', ' ':
			out = append(out, '-')
		default:
			out = append(out, r)
		}
	}
	return string(out)
}

// Close 关闭外壳日志文件。
func Close() {
	mu.Lock()
	defer mu.Unlock()
	if appFile != nil {
		_ = appFile.Close()
		appFile = nil
	}
}

// Printf 便捷包装。
func Printf(format string, args ...any) {
	App().Output(2, fmt.Sprintf(format, args...))
}
