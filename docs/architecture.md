# AriaNg Desktop 技术架构方案

> 目标：把 Web 版 [AriaNg](https://github.com/mayswind/AriaNg) 壳化为本地 **WebView2 桌面窗口**；UI 本期复用 AriaNg 静态产物，**功能协议保持 aria2 JSON-RPC 兼容**；底层可在三个内核之间切换：原版 aria2、aria2-next、aria2-rust。

## 1. 范围与本期决策

| 项 | 决策 |
|---|---|
| UI 策略 | 本期壳化复用 AriaNg 构建产物；通信层按可重写解耦，后续可逐页替换前端 |
| 内核交付 | 内置原版 aria2 作为默认；aria2-next / aria2-rust 按需下载或由用户指定本地可执行文件路径 |
| 平台 | Windows 优先；业务层纯 Go 跨平台可编译，外壳抽象预留 macOS / Linux |
| 鉴权 | 内核 RPC 只监听 `127.0.0.1`，自动生成 `rpc-secret`，不对外开放 |

## 2. 外壳技术栈对比与推荐

| 路线 | 优点 | 缺点 | 结论 |
|---|---|---|---|
| **Go + zzl/go-webview2（零 cgo，自建 Win32 窗口）** | 已有可复用的踩坑经验（DPI 补偿、COM 指针作用域、Loader 预加载、任务栏图标、剪贴板兜底）；`CGO_ENABLED=0` 可在 Linux 交叉编译单 exe；子进程管理 / HTTP·WS 客户端用标准库最直接；业务层纯 Go 便于跨平台预留 | WebView2 窗口封装需自行维护；需随包携带 `WebView2Loader.dll` | **推荐** |
| Rust + Tauri v2 / webview2-com | 与 rust 内核同语言；Tauri 跨平台壳封装成熟 | 本期 Windows 优先；仍需 Rust 工具链 + 前端链；Linux 交叉编译 Windows 产物链路比 Go 重；本地窗口/COM 无现成经验沉淀 | 备选（跨平台诉求变强时再评估） |
| Electron | 前端生态无缝、跨平台最成熟 | 体积百 MB 级、内存占用高；与"轻量本地壳 + 内核管理器"定位不符 | 不采用 |
| C# / .NET + WebView2 | WebView2 官方 SDK 封装最好、Windows 原生 | 跨平台预留弱；需 .NET 运行时或自包含发布；与现有 Go/Rust 技术栈不一致 | 不采用 |

**推荐结论：Go + zzl/go-webview2。** 窗口壳层通过 `shell` 接口抽象，业务层（内核管理、RPC、配置、代理、桥）不依赖 Win32；未来若换 Tauri / 其他壳，仅替换 `shell` 实现。

## 3. 分层架构

```
┌──────────────────────────────────────────────────────────┐
│  WebView2 窗口                                            │
│  └─ 前端：AriaNg 静态产物（index.html / js / css）        │
│        │  postMessage 进程内消息桥（无端口、无令牌）         │
├────────┼──────────────────────────────────────────────────┤
│ 外壳层 shell（Win32 / WebView2，build tag: windows）       │
├────────┴──────────────────────────────────────────────────┤
│ 业务层（纯 Go，跨平台可编译）                              │
│  ├─ core.Manager   内核生命周期：拉起/健康探测/优雅停止     │
│  ├─ core.Registry  三内核元数据、资产名、启动参数、能力集  │
│  ├─ rpc.Client     aria2 JSON-RPC(HTTP) + WS 通知订阅      │
│  ├─ proxy          本地 RPC 代理（可选，转发当前内核）      │
│  ├─ config        本地配置读写（原子落盘）                  │
│  └─ bridge        前端消息桥：请求路由 + 事件推送           │
└──────────────────────────────────────────────────────────┘
```

### 3.1 进程模型

- 桌面进程（本程序）负责拉起内核子进程，不把内核作为库链接。
- 内核监听 `127.0.0.1:6800`（端口可配置），secret 由配置自动生成。
- 前端默认连接由桥下发的 `endpoint + secret`；切换内核时端口保持不变，前端无感知。

## 4. 三内核兼容矩阵

| 能力 / 协议 | aria2 1.37.0（原版） | aria2-next 3.1.5 | aria2-rust 0.3.15 |
|---|---|---|---|
| HTTP / HTTPS | ✅ | ✅（libcurl，HTTP/2） | ✅ |
| FTP / SFTP | ✅ | ✅（libcurl+libssh2） | ✅（SFTP 需 full 包） |
| BitTorrent / 磁力 / DHT / PEX | ✅ | ✅（libtorrent-rasterbar 2.1） | ✅（DHT/Tracker/PEX/MSE/uTP/LPD） |
| Metalink | ✅ | ✅（v4） | ✅（需 full 包） |
| ED2K / Kad | ❌ | ✅ | ❌ |
| HLS(m3u8) / DASH | ❌ | ✅（GPAC+FFmpeg） | ✅（FFmpeg，HLS） |
| JSON-RPC over HTTP `/jsonrpc` | ✅ | ✅ | ✅ |
| JSON-RPC over WebSocket `/jsonrpc` | ✅ | ✅ | ✅ |
| XML-RPC `/rpc` | ✅ | ✅ | ✅ |
| 鉴权 `token:` 首参数 | ✅ | ✅ | ✅ |
| Windows x64 资产 | 官方 release 不直附 Win 二进制，来源打包阶段核实 | `aria2-next-3.1.5-windows-x86_64.exe`（单文件） | `aria2-x86_64-windows-standard.zip`（BT+RPC；另有 minimal/full） |

> 兼容策略：前端/业务层只使用三内核共有的核心方法集（`addUri` / `addTorrent` / `remove` / `pause` / `unpause` / `tellStatus` / `tellActive` / `tellWaiting` / `tellStopped` / `getGlobalStat` / `getUris` / `getFiles` / `getPeers` / `getGlobalOption` / `changeGlobalOption` / `getOption` / `changeOption` / `getVersion` / `saveSession` / `shutdown` / `system.multicall` 等）。内核专有能力（ED2K、HLS 轨道选择等）通过能力标签在 UI 上灰度开放。

## 5. 目录结构

```
aria-ng-desktop/
├── cmd/desktop/            # 程序入口
├── internal/
│   ├── config/             # 配置模型 + 原子落盘
│   ├── core/               # 内核注册表 + 生命周期管理器
│   ├── rpc/                # aria2 JSON-RPC / WS 客户端
│   ├── proxy/              # 本地 RPC 代理（可选转发）
│   ├── bridge/             # 前后端消息桥
│   └── shell/              # 外壳抽象接口 + WebView2(Win) / 其他平台 stub
├── web/                    # AriaNg 静态产物接入位（产物打包阶段放入）
├── scripts/                # 构建 / 启动脚本
└── docs/architecture.md    # 本文件
```

## 6. 启动与内核切换流程

1. 读取本地配置（内核选择、端口、secret、下载目录、各内核二进制路径）。
2. `core.Manager` 按选择解析内核二进制路径：内置目录 → 用户指定路径 → 未就绪则提示按需下载。
3. 组装启动参数（RPC 开关、监听地址/端口、secret、会话文件、下载目录），拉起子进程。
4. 轮询 `aria2.getVersion` 直至就绪；通过桥把 `endpoint / secret / version / 能力集` 下发前端。
5. 退出时先 `aria2.shutdown` 优雅停止，超时（默认 5s）强杀子进程。
6. 切换内核：停止当前内核 → 改配置 → 按新内核重复 2–4；前端连接信息不变。

## 7. RPC 协议契约

- 传输：HTTP `POST {endpoint}`，Body 为 JSON-RPC 2.0。
- 鉴权：除 `system.*` 外，方法首参数为 `"token:<secret>"`。
- 通知：WebSocket `ws://host:port/jsonrpc`，接收 `onDownloadStart / onDownloadStop / onDownloadComplete / onDownloadError / onDownloadBtComplete` 等事件。
- 业务层对返回字段做宽容解析（缺失字段给零值），隔离三内核响应差异。

## 8. 里程碑

| 阶段 | 交付 |
|---|---|
| M1 骨架（已完成） | 工程骨架可编译；内核注册表与生命周期；RPC 客户端；配置落盘；消息桥；WebView2 壳抽象；AriaNg 产物接入位与启动脚本 |
| M2 壳化（代码侧完成，待真机联调） | WebView2 窗口实现；双向消息桥；AriaNg 默认 RPC 配置注入；RPC 兼容矩阵 |
| M3 多内核（代码侧完成，待真机联调） | GitHub Release 下载器（exe/zip 就位、防穿越）；内核列表/选择/安装桥；listMethods/listNotifications 能力探测；兼容差异适配 |
| M4 成品化 | 打包脚本、图标、版本信息、绿色便携目录布局、崩溃与日志；Windows 真机联调收口 |

## 9. 风险与待核实项

- **原版 aria2 Windows 二进制来源**：官方 GitHub release 未直附 Win64 可执行文件，M2 前需确认可信打包来源（或自行交叉编译）。
- **三内核 RPC 细节差异**：方法参数顺序、返回字段、通知事件名可能有出入，需在 M2/M3 用真实链路逐项核对。
- **AriaNg 配置存储**：AriaNg 默认把 RPC 地址/secret 存 localStorage；壳化后需在加载时注入默认连接信息，避免用户手填。
- **WebView2 Loader**：`WebView2Loader.dll` 需按架构随包携带，并在进程内预加载（见既有踩坑记录）。
