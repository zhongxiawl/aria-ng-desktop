# AriaNg Desktop

把 Web 版 [AriaNg](https://github.com/mayswind/AriaNg) 壳化为本地 **WebView2 桌面窗口**：UI 本期复用 AriaNg 静态产物，**功能协议保持 aria2 JSON-RPC 兼容**；底层可在三个下载内核之间切换。

| 内核 | 仓库 | 说明 |
|---|---|---|
| aria2 原版 | [aria2/aria2](https://github.com/aria2/aria2) | C++ 原版，功能基线 |
| aria2-next | [AnInsomniacy/aria2-next](https://github.com/AnInsomniacy/aria2-next) | C++ 重写，兼容 RPC，新增 ED2K / HLS / DASH |
| aria2-rust | [balovess/aria2_rust](https://github.com/balovess/aria2_rust) | Rust 重写，JSON-RPC/WS 对齐原版 |

## 架构

分层设计与外壳栈选型对比见 [`docs/architecture.md`](docs/architecture.md)。

```
WebView2 窗口 ── 前端(AriaNg 静态产物)
      │  postMessage 进程内消息桥
外壳层 shell（Win32/WebView2，build tag 隔离）
业务层（纯 Go，跨平台可编译）
  ├─ core    内核注册表 + 下载器 + 生命周期（拉起/探测/优雅停止）
  ├─ rpc     aria2 JSON-RPC(HTTP) + WS 通知客户端 + 能力探测
  ├─ proxy   本地 RPC 代理（可选）
  ├─ config  配置原子落盘
  └─ bridge 前端消息桥（请求路由 + 事件推送）
```

## 目录

```
cmd/desktop/        程序入口与桥方法注册
internal/config/    配置模型 + 密钥生成 + 原子落盘（默认本机免鉴权）
internal/core/      注册表、下载器、生命周期管理器
internal/rpc/       JSON-RPC / WebSocket 客户端、能力探测
internal/proxy/     本地 RPC 代理（可选转发，预留）
internal/bridge/    前后端消息桥
internal/shell/     外壳抽象 + WebView2(Win) / 其他平台 stub
web/                AriaNg 静态产物接入位 + bridge.js
scripts/            构建 / 启动脚本
docs/               架构方案 + RPC 兼容矩阵
```

## 桥方法（前端 ↔ 外壳）

| 方法 | 用途 |
|---|---|
| `core.status` | 当前实例状态、连接信息、方法/通知集 |
| `core.list` | 全部内核清单：就绪状态、能力集、是否自动下载、是否当前/运行中 |
| `core.install` | 从 GitHub Release 下载并就位指定内核 |
| `core.switch` | 切换内核并持久化 |
| `core.capabilities` | 当前运行内核能力集 |
| `core.updates` | 各内核当前版本、上游最新标签、是否可更新、安装/选中/运行态与能力集 |
| `core.update` | 手动把指定内核更新到上游最新 release；运行中先停释放占用，更新后回切 |
| `config.get` | 当前配置：对外 RPC 地址/密钥、主题、下载目录、内核选择 |
| `config.setTheme` | 持久化界面主题：`light` / `dark` / `system`（跟随系统） |
| `config.setSecret` | 切换 RPC 鉴权：`regen` 重新生成随机密钥、`noAuth` 本机免鉴权；变更后重启内核生效 |

## 便携目录布局（绿色版，全部锚定 exe 同级）

```
dist-runtime/
├── aria-ng-desktop.exe      # GUI 子系统（无黑色控制台），PE 含图标/版本信息
├── WebView2Loader.dll
├── web/                     # AriaNg 静态产物（views/ 模板、langs/ 语言包）
├── bin/                     # 内置内核二进制
│   ├── aria2-next/aria2-next.exe
│   ├── aria2-rust/aria2c.exe
│   └── aria2c.exe           # 原版（需手动放置/指定路径）
├── downloads/               # 运行时生成：默认下载目录（--dir 锚定此处，可在配置覆盖）
├── data/                    # 运行时生成：config.json、webview2/（用户数据目录）
└── logs/                    # 运行时生成：app.log、core-<id>.log
```

配置、日志、WebView2 用户数据均落在 exe 同级 `data/`、`logs/`，不写系统 APPDATA；
删除整个目录即完成卸载。

## 构建与运行

环境：Go 1.23+，纯 Go 零 cgo。

```bash
# 交叉编译 Windows 便携版 exe（Linux/macOS 均可），VERSION 可覆盖
VERSION=0.2.1 bash scripts/build.sh
# 产物：dist-runtime/aria-ng-desktop.exe
```

运行：把 `web/`、`bin/`、`WebView2Loader.dll` 与 exe 放在同一目录，直接双击 exe。

> 前端产物：AriaNg Release 静态包解压到 `web/`（模板 `views/`、语言包 `langs/` 需齐全）。
> 内核管理：侧边栏「内核管理」项，点击后在右侧主内容区打开独立卡片页面，可查看三内核版本/能力、下载、切换、检查更新与手动更新，并查看 RPC 连接信息、免鉴权/恢复密钥。
> 主题（浅色/深色/跟随系统）由上游 AriaNg 设置页自身管理，外壳不再提供主题切换按钮。

## 外部浏览器扩展 / 脚本接入

内核仅绑定 `127.0.0.1`，默认本机免鉴权，浏览器扩展可零配置直连：

| 项 | 值 |
|---|---|
| JSON-RPC 地址 | `http://127.0.0.1:6800/jsonrpc`（或 `http://localhost:6800/jsonrpc`） |
| 接口类型 | JSON-RPC（HTTP POST，`Content-Type: application/json`） |
| 密钥 / token | 默认免鉴权留空；开启密钥后填面板展示的明文密钥（RPC 首参 `token:<secret>`） |
| 端口 | 6800（见 `data/config.json` 的 `rpcPort`） |

> 路径说明：`/jsonrpc` 为 JSON-RPC，`/rpc` 为 XML-RPC；主流 aria2 扩展/脚本默认使用 `/jsonrpc`。
> 从 HTTPS 网页页面直接发起跨域请求到 `http://localhost` 可能被浏览器 Mixed Content 拦截；改用浏览器扩展后台脚本（background）或油猴脚本发起，不受该限制。
> 面板「RPC 连接」行可直接复制地址与密钥。

## 当前进度

### M1 骨架（已完成）

- [x] 工程骨架，业务层跨平台编译通过，Windows 交叉编译通过
- [x] 三内核注册表（元数据 / 资产名 / 能力集 / 默认参数）
- [x] 内核生命周期：拉起、就绪探测、优雅停止 / 超时强杀
- [x] aria2 JSON-RPC 客户端（token 注入、multicall、版本探测）
- [x] WebSocket 通知订阅并经桥推前端
- [x] 配置模型与原子落盘（内核选择、端口、secret、下载目录）
- [x] 消息桥路由（`core.status` / `core.switch` / `config.get`）

### M2 壳化（已完成，真机联调通过）

- [x] Windows WebView2 窗口实现：Win32 建窗、DPI 补偿、COM scope、Loader 预加载、本地 `file://` 加载
- [x] 双向消息桥：前端请求路由到业务层、业务事件回推前端；`web/bridge.js` 独立封装
- [x] AriaNg 默认 RPC 配置注入（已核实 localStorage 键 `AriaNg.Options`、字段与 secret base64）
- [x] 三内核 RPC 兼容矩阵与宽容解析要点（见 [`docs/rpc-compatibility.md`](docs/rpc-compatibility.md)）

### M3 多内核（已完成，真机联调通过）

- [x] 内核下载器：查 GitHub latest release、按标签选 Windows x64 资产、exe 直放 / zip 解压就位、防路径穿越、落盘配置
- [x] 内核列表/选择桥：`core.list`（就绪/能力/选中/运行态）、`core.install`、`core.switch`、`core.capabilities`
- [x] 能力探测：启动后 `system.listMethods` / `listNotifications` 取可用方法与事件集，探测失败不阻断
- [x] 三内核均可从 GitHub release 自动下载就位（原版取官方 `aria2-<ver>-win-64bit-build1.zip`，包内一层版本目录嵌套二进制，下载器递归定位）；也支持手动指定路径
- [x] 真机联调：next/rust 二进制就位、RPC 链路打通、能力探测不阻断

### M4 成品化（已完成，真机收口通过）

- [x] 日志落盘：外壳 `logs/app.log`、各内核 `logs/core-<id>.log`，带大小上限
- [x] 便携目录：配置/数据/WebView2 用户数据锚定 exe 同级 `data/`，不写 APPDATA
- [x] exe 切 GUI 子系统（windowsgui），消除黑色控制台；PE 图标与版本信息
- [x] 内核管理：侧边栏「内核管理」项，点击在右侧主内容区渲染独立卡片页面，三内核状态/能力徽章、下载、切换、版本号、上游最新标签、可更新徽章与手动更新
- [x] 主题交回上游 AriaNg 设置页管理（浅色/深色/跟随系统），外壳不另设主题按钮
- [x] RPC 鉴权闭环：面板展示对外地址与明文密钥、一键本机免鉴权 / 重新生成；变更后后端重启内核，前端回填凭据并 reload 保持已连接
- [x] 能力裁剪：按当前内核能力集隐藏无 BitTorrent / Metalink 的设置项与新建任务入口；SPA 重渲染后定时重应用，能力变更事件触发重裁
- [x] 默认下载目录锚定 exe 同级 `downloads/`（`--dir`），避免下载物散落到内核 cwd
- [x] 真机复核：冷启动直连、rust ↔ next 双向切换保持已连接、F5 刷新中文不回退、端到端下载落盘并进入已完成；密钥重新生成 / 免鉴权双向闭环均保持已连接
- [x] 健壮性加固：配置加载归一化（端口/窗口/空值回填、UTF-8 BOM 容忍）、静态产物目录与入口校验、相对下载目录转绝对、停止/切换回收 RPC 与 WS 连接、切换后重订阅通知、multicall 子调用补齐 token、核心逻辑补单元测试
- [x] 原版 aria2 Win64 可信来源：官方 GitHub release `release-1.37.0` 附 `aria2-1.37.0-win-64bit-build1.zip`，已接入自动下载
- [x] 能力裁剪细调：缺 BitTorrent / Metalink / FTP·SFTP 时隐藏对应设置项；ed2k / hls 在上游界面无独立设置菜单，无需裁剪
- [x] 壳内兼容代理：静态服务上的 `/rpc`、`/jsonrpc` 统一转发到当前内核（切换内核随就绪回调更新目标），供老脚本经壳内本地地址访问；外部扩展仍直连内核 6800 `/jsonrpc`

### M5 成品加固（已完成，回归通过）

- [x] 窗口/任务栏自定义图标：PE 组图标资源 + `WM_SETICON` 大/小图标，标题栏与任务栏不再回退系统空白图标
- [x] 系统托盘：注册通知区域图标，右键菜单「显示主窗口 / 退出」，双击托盘恢复主窗口；关闭按钮隐藏到托盘而非退出，退出时回收托盘图标与内核子进程
- [x] 单实例：命名互斥量保证仅一个外壳；第二实例检测到已有实例后投递自定义消息，由第一实例在自身消息循环内恢复并前置窗口（规避跨进程前台锁限制）
- [x] 隐藏恢复白屏修复：隐藏时 `SetIsVisible(0)` 释放 WebView2 可见表面，恢复时 `SetIsVisible(1)` + 重设边界；托盘双击/菜单/第二实例激活路径一致
- [x] 代理与下载器加固：转发客户端带超时并沿用上游状态码/内容类型；下载临时文件写后原子改名，失败清理残留；静态服务关闭带超时
- [x] 测试补全：代理转发/不可达 502、静态目录校验与可达、消息桥路由/未注册/事件推送、版本号归一化等跨平台单测

## 后续里程碑（待真机点验）

- 托盘右键菜单、双击恢复、退出回收内核的肉眼点验（自动化无法访问通知区域，代码路径已实现）。
- 原版 aria2 Win64 在线下载 / 检查更新链路：本机匿名访问 GitHub API 受 60 次/小时限流（HTTP 403），配置环境变量 `GITHUB_TOKEN` 后可解除；下载器同时读取 `HTTP_PROXY`/`HTTPS_PROXY` 环境变量代理。

## 风险与待核实

- 原版 aria2 取官方 release 附的 Win64 build zip；若上游将来更换资产命名或目录结构，下载器的 `AssetTags` 匹配与递归定位需同步核对。
- 三内核在方法参数、返回字段、通知事件名上可能有细节差异，需真实链路逐项核对（清单见兼容文档 §6）。
- 注入键名 `AriaNg.Options`（兜底同时写 `Options`）已真机核对：文档创建前写入须带全量默认字段，否则 AriaNg 读到残缺对象不再补默认、主区静默不编译。
- GitHub 匿名 API 限流：未带凭据访问 `api.github.com` 为 60 次/小时，超限返回 403/401；下载器读取 `GITHUB_TOKEN` 环境变量作 Bearer 凭据，网络需走代理时设置 `HTTP_PROXY`/`HTTPS_PROXY`（Go `http.Client` 读环境变量代理，不读 Windows 注册表系统代理）。
- `secret` 属运行期可变凭据：注入脚本不用启动快照覆盖 localStorage 已有值，仅在字段缺失时兜底，避免前端切换密钥后 reload 被回退；主题偏好由上游设置页自行读写。
