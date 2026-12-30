//go:build windows

package shell

import (
	"syscall"
	"unsafe"

	"github.com/zzl/go-win32api/v2/win32"
)

const (
	singleInstanceMutex = "Local\\AriaNgDesktopSingleInstance"
	errAlreadyExists     = 183 // ERROR_ALREADY_EXISTS
	// wmActivateMain 由第二实例投递给已有实例，触发其在自身消息循环内恢复窗口。
	wmActivateMain = win32.WM_APP + 2
)

var (
	kernel32         = syscall.NewLazyDLL("kernel32.dll")
	procCreateMutexW = kernel32.NewProc("CreateMutexW")
	procCloseHandle  = kernel32.NewProc("CloseHandle")
	procFindWindowW  = kernel32.NewProc("FindWindowW")
	procPostMessageW = kernel32.NewProc("PostMessageW")
)

// ensureSingleInstance 通过命名互斥量保证只有一个外壳实例；第二实例检测到
// 已有实例后，尝试把已有窗口从托盘恢复并前置，然后由调用方退出。
func ensureSingleInstance() (func(), bool) {
	name, _ := syscall.UTF16PtrFromString(singleInstanceMutex)
	handle, _, err := procCreateMutexW.Call(0, 1, uintptr(unsafe.Pointer(name)))
	already := err == syscall.Errno(errAlreadyExists)

	release := func() {
		if handle != 0 {
			procCloseHandle.Call(handle)
		}
	}

	if already {
		// 跨进程直接 ShowWindow/SetForeground 受前台锁限制；改为投递自定义消息，
		// 由已有实例在自身消息循环里调 showMainWindow 恢复前置。
		if cls, _ := syscall.UTF16PtrFromString(classWindowName); cls != nil {
			hw, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(cls)), 0)
			if hw != 0 {
				procPostMessageW.Call(hw, uintptr(wmActivateMain), 0, 0)
			}
		}
	}
	return release, already
}
