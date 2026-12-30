package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadStripsBOM(t *testing.T) {
	dir := t.TempDir()
	SetDataDir(dir)
	defer SetDataDir("")

	body := "{\"rpcPort\": 7123, \"rpcSecret\": \"abc\", \"theme\": \"dark\"}"
	if err := os.WriteFile(filepath.Join(dir, "config.json"), append([]byte{0xEF, 0xBB, 0xBF}, []byte(body)...), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := Load()
	if err != nil {
		t.Fatalf("带 BOM 的配置应可解析, err=%v", err)
	}
	if c.RpcPort != 7123 {
		t.Errorf("BOM 后端口解析错误, got %d", c.RpcPort)
	}
	if c.RpcSecret != "abc" {
		t.Errorf("BOM 后密钥解析错误, got %q", c.RpcSecret)
	}
	if c.Theme != "dark" {
		t.Errorf("BOM 后主题解析错误, got %q", c.Theme)
	}
}

func TestNormalizeDefaults(t *testing.T) {
	c := Default()
	c.normalize()
	if c.RpcPort != 6800 {
		t.Errorf("默认端口应为 6800, got %d", c.RpcPort)
	}
	if c.SelectedCore != "aria2" {
		t.Errorf("默认内核应为 aria2, got %s", c.SelectedCore)
	}
	if c.Window.Width != 1280 || c.Window.Height != 800 {
		t.Errorf("默认窗口尺寸错误: %dx%d", c.Window.Width, c.Window.Height)
	}
	if c.CoreBinaries == nil {
		t.Error("CoreBinaries 不应为 nil")
	}
	if c.RpcSecret != "" {
		t.Errorf("默认应免鉴权（本机回环），got %q", c.RpcSecret)
	}
}

func TestNormalizeBadValues(t *testing.T) {
	c := Config{
		SelectedCore: "",
		RpcPort:      0,
		Window:       WindowConfig{Width: 100, Height: 50},
	}
	c.normalize()

	if c.SelectedCore != "aria2" {
		t.Errorf("空内核 ID 应回退 aria2, got %q", c.SelectedCore)
	}
	if c.RpcPort != 6800 {
		t.Errorf("非法端口应回退 6800, got %d", c.RpcPort)
	}
	if c.Window.Width != 1280 || c.Window.Height != 800 {
		t.Errorf("非法窗口尺寸应回退默认, got %dx%d", c.Window.Width, c.Window.Height)
	}
}

func TestNormalizeTheme(t *testing.T) {
	c := Config{Theme: "bogus"}
	c.normalize()
	if c.Theme != "system" {
		t.Errorf("非法主题应回退 system, got %q", c.Theme)
	}
	for _, want := range []string{"light", "dark", "system"} {
		c := Config{Theme: want}
		c.normalize()
		if c.Theme != want {
			t.Errorf("合法主题 %q 应保留, got %q", want, c.Theme)
		}
	}
}

func TestNormalizeOutOfRangePort(t *testing.T) {
	c := Config{RpcPort: 70000, CoreBinaries: nil}
	c.normalize()
	if c.RpcPort != 6800 {
		t.Errorf("超范围端口应回退 6800, got %d", c.RpcPort)
	}
	if c.CoreBinaries == nil {
		t.Error("nil CoreBinaries 应回填空 map")
	}
}
