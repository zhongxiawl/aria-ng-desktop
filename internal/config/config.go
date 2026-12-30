// Package config 负责本地配置模型与原子落盘。
// 配置不依赖任何桌面外壳，跨平台可编译。
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// dataDir 为便携模式下的应用数据目录（exe 同级 data/）；为空时回退系统用户配置目录。
var dataDir string

// SetDataDir 设置应用数据目录（便携模式：exe 同级 data/）；传空回退系统用户配置目录。
func SetDataDir(dir string) { dataDir = dir }

// Config 是本地持久化的全部用户可配置项。
type Config struct {
	// SelectedCore 当前选用的内核 ID（见 core.Registry）。
	SelectedCore string `json:"selectedCore"`
	// RpcPort 内核 RPC 监听端口，默认 6800。
	RpcPort int `json:"rpcPort"`
	// RpcSecret 自动生成的 RPC 鉴权令牌；为空时内核不鉴权（仅本机调试）。
	RpcSecret string `json:"rpcSecret"`
	// DownloadDir 默认下载保存目录。
	DownloadDir string `json:"downloadDir"`
	// CoreBinaries 记录每个内核 ID 对应的本地可执行文件路径；
	// 内置目录命中时留空。
	CoreBinaries map[string]string `json:"coreBinaries"`
	// Theme 界面主题：light（浅色）/ dark（深色）/ system（跟随系统）。
	Theme string `json:"theme"`
	// Window 窗口尺寸偏好。
	Window WindowConfig `json:"window"`
}

// WindowConfig 窗口尺寸偏好。
type WindowConfig struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

// Default 返回一份带默认值的配置。
func Default() Config {
	return Config{
		SelectedCore: "aria2",
		RpcPort:      6800,
		// 默认免鉴权：内核仅绑定 127.0.0.1，本机回环场景下浏览器扩展/脚本可零配置直连，
		// 避免「扩展未填 token 而内核带密钥被拒」。需要隔离时在面板点「重新生成」开启密钥。
		RpcSecret:    "",
		DownloadDir:  "",
		CoreBinaries: map[string]string{},
		Theme:        "system",
		Window: WindowConfig{
			Width:  1280,
			Height: 800,
		},
	}
}

// Dir 返回配置文件所在目录：便携模式为 exe 同级 data/，否则系统用户配置目录。
func Dir() (string, error) {
	if dataDir != "" {
		return dataDir, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "aria-ng-desktop"), nil
}

// Path 返回配置文件完整路径。
func Path() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}

// Load 读取配置；文件不存在时返回默认配置（不报错）。
func Load() (*Config, error) {
	p, err := Path()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		c := Default()
		c.normalize()
		return &c, nil
	}
	if err != nil {
		return nil, err
	}

	c := Default()
	// 兼容外部编辑器/脚本写出的 UTF-8 BOM：标准 JSON 解析器不接受 BOM 前缀。
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, err
	}
	c.normalize()
	return &c, nil
}

// normalize 回填/校正非法或缺失字段，保证运行期拿到的配置处于自洽状态。
// 注意：本包为底层层，不反向依赖 core.Registry；内核 ID 是否合法由 manager
// 拉起时经注册表 Find 兜底，这里只处理空值与基础范围。
func (c *Config) normalize() {
	if c.SelectedCore == "" {
		c.SelectedCore = "aria2"
	}
	if c.RpcPort < 1 || c.RpcPort > 65535 {
		c.RpcPort = 6800
	}
	if c.CoreBinaries == nil {
		c.CoreBinaries = map[string]string{}
	}
	switch c.Theme {
	case "light", "dark", "system":
	default:
		c.Theme = "system"
	}
	if c.Window.Width < 320 || c.Window.Width > 4096 {
		c.Window.Width = 1280
	}
	if c.Window.Height < 240 || c.Window.Height > 4096 {
		c.Window.Height = 800
	}
}

// Save 原子写配置：先写临时文件再 rename，避免中断时损坏配置。
func (c *Config) Save() error {
	p, err := Path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}

	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}

	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// GenerateSecret 生成 n 位十六进制随机令牌。
func GenerateSecret(n int) string {
	return secretHex(n)
}
