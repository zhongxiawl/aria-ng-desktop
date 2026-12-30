// AriaNg Desktop 本地桥封装（WebView2 进程内通信，无网络端口）。
// 与外壳注入的内置脚本行为一致；本文件供自研前端或调试时直接引用。
//
// 用法：
//   __desktopBridge__.call('core.status').then(...)
//   __desktopBridge__.onEvent(function (event, payload) { ... })
(function (global) {
  if (global.__desktopBridge__) return;

  var pending = {};
  var seq = 0;
  var evtHandler = null;

  function post(msg) {
    if (global.chrome && global.chrome.webview) {
      global.chrome.webview.postMessage(msg);
    }
  }

  function onMessage(e) {
    var data = e && e.data;
    if (!data) return;
    if (data.type === 'event') {
      if (evtHandler) evtHandler(data.event, data.payload);
      return;
    }
    var p = pending[data.id];
    if (!p) return;
    delete pending[data.id];
    if (data.ok) p.resolve(data.result);
    else p.reject(new Error(data.error || 'rpc error'));
  }

  if (global.chrome && global.chrome.webview) {
    global.chrome.webview.addEventListener('message', onMessage);
  }

  global.__desktopBridge__ = {
    // 调用外壳业务方法，返回 Promise<result>。
    call: function (method, req) {
      return new Promise(function (resolve, reject) {
        var id = ++seq;
        pending[id] = { resolve: resolve, reject: reject };
        post({ id: id, method: method, req: req || {} });
      });
    },
    // 订阅内核事件（aria2.onDownloadComplete 等）。
    onEvent: function (handler) { evtHandler = handler; },
    // 是否运行在桌面外壳内。
    isDesktop: !!(global.chrome && global.chrome.webview)
  };
})(typeof window !== 'undefined' ? window : this);
