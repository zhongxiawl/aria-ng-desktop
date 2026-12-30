//go:build windows

package core

import (
	"os/exec"
	"syscall"
)

// hideConsoleWindow 让内核子进程不弹出控制台窗口。
// CREATE_NO_WINDOW(0x08000000) 不分配控制台；HideWindow 隐藏可能创建的窗口。
func setProcAttr(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000,
	}
}
