//go:build !windows

package core

import "os/exec"

// 非 Windows 平台无控制台窗口概念，占位为空实现。
func setProcAttr(cmd *exec.Cmd) {}
