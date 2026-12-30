# 前端产物接入位（AriaNg 静态壳化）

本期 UI 复用 [AriaNg](https://github.com/mayswind/AriaNg) 构建产物，不重写页面；本目录放置其静态文件。

## 1. 放入产物

1. 下载 AriaNg Release 静态包（含 `index.html`、`js/`、`css/`、`langs/` 等）。
2. 解压后把文件直接放到本目录，使 `web/index.html` 存在。`bridge.js` 已随仓库提供，勿覆盖。

```
web/
├── index.html      # AriaNg 产物（打包阶段放入）
├── bridge.js      # 本地桥封装（仓库自带）
├── js/  css/  langs/ ...
```

> 当前仓库只保留接入说明与桥封装；AriaNg 产物在打包阶段放入，不纳入版本管理。

## 2. 已核实的 AriaNg 配置存储机制

源码核对自 `mayswind/AriaNg`（`ariaNgSettingService.js` / `constants.js` / `configuration.js`）：

- 存储：`angular-local-storage`，前缀 `AriaNg`，localStorage 键 **`AriaNg.Options`**（兜底兼容键 `Options`）。
- 默认服务器连接字段（写入顶层 options）：

  | 字段 | 含义 | 本期注入值 |
  |---|---|---|
  | `rpcHost` | 主机 | `127.0.0.1` |
  | `rpcPort` | 端口（字符串） | `6800` |
  | `rpcInterface` | RPC 接口名 | `jsonrpc` |
  | `protocol` | `http/https/ws/wss` | `http` |
  | `httpMethod` | HTTP 方法 | `POST` |
  | `secret` | 鉴权令牌，**存储时 base64** | 外壳自动生成 |
  | `rpcAlias` | 别名 | 本地内核 |
  | `rpcRequestHeaders` | 自定义请求头 | 空 |

- 地址拼接：`protocol://rpcHost:rpcPort/rpcInterface`，即 `http://127.0.0.1:6800/jsonrpc`。

外壳在文档创建脚本中于 Angular 引导前写入上述默认配置；切换内核时端口保持不变，前端无感知。

## 3. 本地桥（自研前端 / 调试用）

`bridge.js` 封装进程内消息桥，与外壳内置注入脚本一致：

```js
__desktopBridge__.call('core.status').then(s => console.log(s));
__desktopBridge__.onEvent((event, payload) => console.log(event, payload));
```

已接线的桥方法：`core.status`、`core.switch`、`config.get`。
AriaNg 自身通过其 RPC 服务直连内核 JSON-RPC，不走本桥；本桥面向设置页与后续自研前端。

## 4. 可选：RPC 代理

若后续希望切换内核时前端完全无感知，可启用 `internal/proxy`：前端连本地代理固定端口，代理转发到当前内核并统一注入 secret。本期默认前端直连内核。

## 5. 重写预留

通信层（`internal/bridge`、`internal/rpc`）与页面解耦：后续替换为自研前端时，只需新页面调用同一批桥方法 / RPC 方法，内核管理逻辑不动。
