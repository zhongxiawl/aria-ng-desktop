# 三内核 RPC 兼容核对清单

> 本文区分「已核实」与「待真机核对」。静态结论来自三内核官方仓库 README / 发布说明 / crates.io；真实链路行为以 M2/M3 真机联调为准。

## 1. 传输与端点

| 项 | aria2 1.37.0 | aria2-next 3.1.5 | aria2-rust 0.3.15 |
|---|---|---|---|
| JSON-RPC over HTTP | ✅ `/jsonrpc` | ✅ | ✅ `/jsonrpc` |
| JSON-RPC over WebSocket | ✅ `/jsonrpc` | ✅ | ✅ `/jsonrpc` |
| XML-RPC | ✅ `/rpc` | ✅ | ✅ `/rpc` |
| JSON-RPC 版本 | 2.0 | 2.0 | 2.0 |
| 鉴权 | `token:<secret>` 首参数 | 同左 | 同左；未配置 `rpc-secret` 时不鉴权 |
| 默认端口 | 6800 | 6800 | 6800 |

> 真机实测（aria2-rust 0.3.15，免鉴权）：`POST /jsonrpc` 的 `getVersion` / `addUri` 返回 200 并正常入队；OPTIONS 预检回 `Access-Control-Allow-Origin: *`。`GET` query 形式 rust 内核回 500，外部扩展请一律用 POST。`/rpc` 为 XML-RPC 端点，JSON 体打入会回 XML-RPC fault；根路径与其他未注册路径返回 404。外部浏览器扩展/脚本请使用 `POST /jsonrpc`。
> 外壳默认本机免鉴权（仅绑 127.0.0.1）；需要隔离时在面板开启随机密钥，扩展首参带 `token:<secret>`。
> 壳内兼容代理：静态服务把 `/rpc` 与 `/jsonrpc` 统一转发到当前内核的 JSON-RPC 端点（切换内核随就绪回调更新目标），供老脚本经壳内本地地址访问；此处 `/rpc` 已被壳层复用为 JSON-RPC 入口，与内核原生 XML-RPC `/rpc` 不是一回事。外部扩展直连内核 6800 时仍用 `/jsonrpc`。

## 2. 基线共有方法集（前端/业务层只使用这一档）

下列方法为 aria2 标准基线，三内核在常规路径上均应可用；业务层据此封装。

**任务管理**

| 方法 | aria2 | next | rust |
|---|---|---|---|
| `aria2.addUri` | ✅ | ✅ | ✅ |
| `aria2.addTorrent` | ✅ | ✅ | ✅ |
| `aria2.addMetalink` | ✅ | ✅ | ⚠️ 需 full / Metalink 特性 |
| `aria2.remove` | ✅ | ✅ | ✅ |
| `aria2.forceRemove` | ✅ | ✅ | ✅ |
| `aria2.pause` / `pauseAll` | ✅ | ✅ | ✅ |
| `aria2.forcePause` / `forcePauseAll` | ✅ | ✅ | ✅ |
| `aria2.unpause` / `unpauseAll` | ✅ | ✅ | ✅ |
| `aria2.tellStatus` | ✅ | ✅ | ✅ |
| `aria2.tellActive` | ✅ | ✅ | ✅ |
| `aria2.tellWaiting` | ✅ | ✅ | ✅ |
| `aria2.tellStopped` | ✅ | ✅ | ✅ |
| `aria2.getUris` | ✅ | ✅ | ✅ |
| `aria2.getFiles` | ✅ | ✅ | ✅ |
| `aria2.getServers` | ✅ | ✅ | ✅ |
| `aria2.getPeers` | ✅ | ✅ | ⚠️ 见 §4 已知差异 |

**全局与会话**

| 方法 | aria2 | next | rust |
|---|---|---|---|
| `aria2.getGlobalStat` | ✅ | ✅ | ✅ |
| `aria2.getGlobalOption` / `changeGlobalOption` | ✅ | ✅ | ✅ |
| `aria2.getOption` / `changeOption` | ✅ | ✅ | ✅ |
| `aria2.getVersion` | ✅ | ✅ | ✅ |
| `aria2.getSessionInfo` | ✅ | ✅ | ✅ |
| `aria2.saveSession` | ✅ | ✅ | ✅ |
| `aria2.shutdown` | ✅ | ✅ | ✅ |
| `aria2.forceShutdown` | ✅ | ✅ | ✅ |
| `system.multicall` | ✅ | ✅ | ✅（保留顺序语义） |
| `system.listMethods` | ✅ | ✅ | ✅ |
| `system.listNotifications` | ✅ | ✅ | ✅ |

## 3. 通知事件（WebSocket）

标准 6 个事件，rust 官方说明为 6 个 notifications；事件名沿用 aria2：

| 事件 | 触发时机 |
|---|---|
| `aria2.onDownloadStart` | 任务开始 |
| `aria2.onDownloadPause` | 任务暂停 |
| `aria2.onDownloadStop` | 任务停止（含暂停/移除） |
| `aria2.onDownloadComplete` | 下载完成 |
| `aria2.onDownloadError` | 下载出错 |
| `aria2.onDownloadBtComplete` | BT 做种完成 |

> 待真机核对：各事件首参是 GID 字符串还是对象；事件在 next/rust 上是否有缺失或改名。

## 4. 已知差异与坑

- **aria2-rust 方法集随特性变化**：minimal / standard / full 包可用方法数不同（最多 42 个）；Metalink、SFTP 需 full。`getPeers` 的 peer 发现归因保留在内部，不全部并入线上响应。
- **aria2-next 专有能力**：ED2K/Kad、HLS(m3u8)/DASH、HTTP/2（libcurl）。这些方法/选项在原版与 rust 上不可用，UI 按能力标签灰度开放。
- **aria2-rust 专有能力**：uTP（BEP29，原版 C++ 无）、CDN 多地址分发；HLS 依赖外部 FFmpeg。
- **响应字段宽容解析**：不同内核对缺失字段可能返回空串、缺省数组或省略键；客户端一律按"字段缺失给零值"处理，不假设字段必存在。
- **类型差异**：端口、连接数等在部分内核返回字符串，部分返回数字；解析时统一宽容转换。

## 5. 客户端宽容解析要点（已在 `internal/rpc` 落地）

- 所有响应经 `json.RawMessage` 二次解析，缺字段不报错。
- 首参 `token:` 注入仅对非 `system.*` 方法生效；`system.multicall` 外层为 system.* 不注入，但每个子调用的 params 需各自把 token 作为首参（客户端已补齐）。
- 版本探测失败时标记内核未就绪，不抛致命错误。
- 启动后调 `system.listMethods` / `system.listNotifications` 取可用方法与事件集；探测失败留空，UI 按基线能力处理，不阻断启动。
- 方法集随内核特性包变化（rust minimal/standard/full），UI 以探测结果为准灰度开放专有功能。

## 5.0 前端能力裁剪规则

注入脚本 `capabilityPolicyScript` 按 `core.capabilities` 返回的能力集隐藏专有入口；上游 SPA 重渲染后每 1s 重应用，能力变更事件触发重裁；探测失败不裁剪（保持全量）。

| 缺失能力 | 隐藏对象 |
|---|---|
| `bittorrent` | 侧边栏 `/settings/aria2/bt`（BitTorrent 设置）、新建任务「Open Torrent File / 种子」入口 |
| `metalink` | 侧边栏 `/settings/aria2/metalink`（Metalink 设置）、新建任务「Open Metalink File」入口 |
| `ftp` / `sftp` | 侧边栏 `/settings/aria2/ftp-sftp`（FTP/SFTP 合并设置页，缺任一协议即隐藏） |

> 裁剪选择器复用上游模板自带的 `data-href-match` 属性；下拉菜单项按文案 `Torrent|种子` / `Metalink` 匹配。ed2k / hls 在上游界面无独立设置菜单，无需裁剪。

## 5.1 前端 RPC 注入与凭据

- localStorage 键 `AriaNg.Options`（兜底同时写 `Options`）；`secret` 字段存 base64，连接时解码为明文并拼 `token:` 前缀。
- 文档创建前注入须带全量上游默认字段（language、extendRpcServers 等），否则读到残缺对象不再补默认、主区静默不编译。
- `secret` 不由启动快照覆盖已有值，仅在字段缺失时兜底；前端切换凭据后自行回填 localStorage 再 reload；主题偏好由上游设置页自行读写。

## 5.2 内核安装与就位

| 内核 | 自动下载 | 资产选择 | 就位方式 |
|---|---|---|---|
| aria2 原版 | ❌ 仅用户指定路径 | — | 手动放置 `bin/aria2c.exe` 或设置里指定路径 |
| aria2-next | ✅ | 名含 `windows-x86_64` 且 `.exe` | 单文件就位 `bin/aria2-next/` |
| aria2-rust | ✅ | 名含 `windows-x86_64` 且 `standard.zip` | 解压就位 `bin/aria2-rust/`（包内文件名 `aria2c.exe`） |

下载走 GitHub 公开 API `releases/<repo>/releases/latest`，先写临时文件再 rename；zip 解压做路径穿越防护。rust zip 内目录结构真机首启时再核对。

## 6. 待真机核对清单（M2/M3）

1. 三内核在同一任务生命周期（新建/暂停/继续/完成/出错/移除）下的返回字段与事件序列。
2. `tellWaiting` / `tellStopped` 分页参数 `offset`、`num` 行为一致性。
3. `getFiles` / `getUris` / `getServers` / `getPeers` 字段结构对齐。
4. 通知事件首参类型与缺失情况。
5. 选项键名（BT、HLS、ED2K 等）在内核间的支持差异。
6. `addTorrent` / `addMetalink` 的 base64 元数据入参格式兼容性。
