// Package core 维护可切换下载内核的注册表与生命周期管理。
package core

// CoreID 内核标识符。
type CoreID string

const (
	// CoreAria2 原版 aria2（C++）。
	CoreAria2 CoreID = "aria2"
	// CoreNext aria2-next（C++ 重写，兼容 aria2 RPC）。
	CoreNext CoreID = "aria2-next"
	// CoreRust aria2-rust（Rust 重写，兼容 aria2 RPC）。
	CoreRust CoreID = "aria2-rust"
)

// Capability 能力标签，用于在 UI 上灰度开放内核专有功能。
type Capability string

const (
	CapHTTP     Capability = "http"
	CapFTP      Capability = "ftp"
	CapSFTP     Capability = "sftp"
	CapBT       Capability = "bittorrent"
	CapMetalink Capability = "metalink"
	CapED2K     Capability = "ed2k"
	CapHLS      Capability = "hls"
)

// CoreSpec 描述一个内核的静态元数据。
type CoreSpec struct {
	ID CoreID
	// DisplayName UI 展示名。
	DisplayName string
	// Description 一句话说明。
	Description string
	// BinaryName 安装后的可执行文件名（Windows 含 .exe）。
	BinaryName string
	// Repo GitHub 仓库 owner/repo；为空表示不自动下载（仅用户指定路径）。
	Repo string
	// AssetTags release 资产名须全部包含的子串（AND 匹配，用于选 Windows x64 资产）。
	AssetTags []string
	// Archive 归档类型：exe（单文件）或 zip（压缩包解压）。
	Archive string
	// InstallSubDir 安装子目录（相对 binDir）；为空表示直接放 binDir 根。
	InstallSubDir string
	// Capabilities 该内核支持的能力集。
	Capabilities []Capability
	// DefaultArgs 在内核基线参数之外追加的特定参数。
	DefaultArgs []string
	// RpcAddrFlag RPC 监听地址选项名（如 --rpc-listen-addr / --rpc-listen-address）；
	// 为空表示该内核无此选项，默认绑定 loopback，启动时不传地址参数。
	RpcAddrFlag string
}

// 归档类型常量。
const (
	ArchiveExe = "exe"
	ArchiveZip = "zip"
)

// Registry 是全部受支持内核的静态清单。
var Registry = []CoreSpec{
	{
		ID:          CoreAria2,
		DisplayName: "aria2 原版",
		Description: "C++ 原版内核，功能基线，兼容性最好。",
		BinaryName:  "aria2c.exe",
		// 官方 GitHub release 附 Win64 压缩包（aria2-<ver>-win-64bit-build1.zip），
		// 包内为一层版本目录嵌套 aria2c.exe，下载器递归定位。
		Repo:          "aria2/aria2",
		AssetTags:     []string{"win-64bit", ".zip"},
		Archive:       ArchiveZip,
		InstallSubDir: "aria2",
		Capabilities:  []Capability{CapHTTP, CapFTP, CapSFTP, CapBT, CapMetalink},
		DefaultArgs:   nil,
		RpcAddrFlag:   "--rpc-listen-addr",
	},
	{
		ID:            CoreNext,
		DisplayName:   "aria2-next",
		Description:   "C++ 重写，兼容 aria2 RPC，新增 ED2K / HLS / DASH。",
		BinaryName:    "aria2-next.exe",
		Repo:          "AnInsomniacy/aria2-next",
		AssetTags:     []string{"windows-x86_64", ".exe"},
		Archive:       ArchiveExe,
		InstallSubDir: "aria2-next",
		Capabilities:  []Capability{CapHTTP, CapFTP, CapSFTP, CapBT, CapMetalink, CapED2K, CapHLS},
		DefaultArgs:   nil,
		// next 无 RPC 监听地址选项，默认绑定 loopback。
		RpcAddrFlag:   "",
	},
	{
		ID:            CoreRust,
		DisplayName:   "aria2-rust",
		Description:   "Rust 重写，JSON-RPC/WS 对齐原版；standard 包含 BT+RPC。",
		BinaryName:    "aria2c.exe",
		Repo:          "balovess/aria2_rust",
		AssetTags:     []string{"windows-x86_64", "standard.zip"},
		Archive:       ArchiveZip,
		InstallSubDir: "aria2-rust",
		Capabilities:  []Capability{CapHTTP, CapFTP, CapBT, CapHLS},
		DefaultArgs:   nil,
		RpcAddrFlag:   "--rpc-listen-address",
	},
}

// Find 按 ID 查内核元数据。
func Find(id CoreID) (*CoreSpec, bool) {
	for i := range Registry {
		if Registry[i].ID == id {
			return &Registry[i], true
		}
	}
	return nil, false
}

// HasCapability 判断内核是否具备某能力。
func (s *CoreSpec) HasCapability(c Capability) bool {
	for _, v := range s.Capabilities {
		if v == c {
			return true
		}
	}
	return false
}
