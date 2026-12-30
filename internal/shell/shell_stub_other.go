//go:build !windows

package shell

import (
	"log"

	"aria-ng-desktop/internal/bridge"
)

// stubApp 在非 Windows 平台给出占位实现，保证业务层可编译。
type stubApp struct {
	width, height int
}

func newPlatform(width, height int) App {
	return &stubApp{width: width, height: height}
}

func ensureSingleInstance() (func(), bool) { return func() {}, false }

func (s *stubApp) Run(_ Frontend, _ *bridge.Bridge) error {
	log.Println("[shell] 当前平台未实现窗口外壳（仅 Windows WebView2 可用）")
	select {}
}
