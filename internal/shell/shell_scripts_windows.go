//go:build windows

package shell

// errorCollectorScript 收集前端未捕获异常到 localStorage，供外壳回读定位。
const errorCollectorScript = `(function(){
  function push(msg){
    try{
      var raw = JSON.parse(localStorage.getItem('AriaNg.DebugErrors') || '[]');
      if (!Array.isArray(raw)) raw = [];
      raw.push(msg);
      if (raw.length > 50) raw = raw.slice(-50);
      localStorage.setItem('AriaNg.DebugErrors', JSON.stringify(raw));
    } catch(e){}
  }
  window.addEventListener('error', function(e){
    push({type:'error', msg: String(e.message || e.error || ''), src: String(e.filename || ''), line: e.lineno || 0});
  });
  window.addEventListener('unhandledrejection', function(e){
    var r = e.reason;
    push({type:'rejection', msg: String((r && r.message) || r || '')});
  });
})();`

// diagProbeScript 文档创建时用同步 XHR 探测模板/语言包可达性，结果写入 localStorage。
const diagProbeScript = `(function(){
  function probe(url){
    try{
      var x = new XMLHttpRequest();
      x.open('GET', url, false);
      x.send();
      return {url:url, status:x.status, len:(x.responseText||'').length, head:(x.responseText||'').slice(0,30)};
    }catch(e){ return {url:url, error:String(e)}; }
  }
  var diag = [probe('views/list.html'), probe('langs/zh_Hans.txt')];
  localStorage.setItem('AriaNg.Diag', JSON.stringify(diag));
})();`

// diagReadScript 外壳回读：探测结果 + Angular 路由状态 + 实时 DOM/配置。
const diagReadScript = `(function(){
  var cw = document.querySelector('.content-body') || {};
  var path=null, absUrl=null, route=null, injErr=null;
  try{
    var inj = angular.element(document.body).injector();
    if (inj) {
      var loc = inj.get('$location');
      path = loc.path(); absUrl = loc.absUrl();
      var r = inj.get('$route');
      route = (r.current && (r.current.originalPath || r.current.templateUrl)) || null;
    }
  }catch(e){ injErr = String(e); }
  return JSON.stringify({
    href: location.href, hash: location.hash, lang: navigator.language,
    path: path, absUrl: absUrl, route: route, injErr: injErr,
    ngViewLen: (cw.innerHTML||'').length, ngViewHTML: (cw.innerHTML||'').slice(0,300),
    diag: JSON.parse(localStorage.getItem('AriaNg.Diag')||'[]'),
    errors: JSON.parse(localStorage.getItem('AriaNg.DebugErrors')||'[]'),
    options: localStorage.getItem('AriaNg.Options')
  });
})()`

// capabilityPolicyScript 按当前内核能力集裁剪专有入口：不具备对应协议能力时，
// 隐藏侧边栏设置项与新建任务文件入口。BT / Metalink / FTP·SFTP 登录页分别裁剪；
// http-ftp-sftp 为 HTTP/FTP/SFTP 通用连接参数页（HTTP 为主项），保留；
// ed2k / hls 在上游界面无独立设置菜单，无需处理。上游 SPA 重渲染后定时重新
// 应用；探测失败不裁剪（保持默认全量）。
const capabilityPolicyScript = `(function(){
  function ready(fn){
    if(document.readyState==='loading'){ document.addEventListener('DOMContentLoaded', fn); } else { fn(); }
  }
  ready(function(){
    if(!(window.chrome && window.chrome.webview)) return;
    var bridge = window.__desktopBridge__;
    if(!bridge) return;
    var caps = [];
    function has(c){ return caps.indexOf(c) >= 0; }

    function hideMatch(sel){
      document.querySelectorAll(sel).forEach(function(n){ n.style.display='none'; });
    }

    function apply(){
      if(!has('bittorrent')){
        hideMatch('[data-href-match="/settings/aria2/bt"]');
      }
      if(!has('metalink')){
        hideMatch('[data-href-match="/settings/aria2/metalink"]');
      }
      // 纯 FTP/SFTP 登录页：缺 ftp 或 sftp 即隐藏；通用连接页 http-ftp-sftp 保留。
      if(!has('ftp') || !has('sftp')){
        hideMatch('[data-href-match="/settings/aria2/ftp-sftp"]');
      }
      document.querySelectorAll('.dropdown-menu a').forEach(function(a){
        var t = (a.textContent || '').trim();
        if(/Torrent|种子/.test(t) && !has('bittorrent')){ a.style.display='none'; }
        if(/Metalink/.test(t) && !has('metalink')){ a.style.display='none'; }
      });
    }

    async function load(){
      try{
        var r = await bridge.call('core.capabilities', {});
        caps = (r && r.capabilities) || [];
      }catch(e){ caps = []; }
      apply();
    }
    load();
    if(bridge.onEvent){
      bridge.onEvent(function(){ load(); });
    }
    setInterval(apply, 1000);
  });
})();`

// bridgeScript 注入前端桥封装：window.__desktopBridge__.call / onEvent。
const bridgeScript = `(function(){
  if (window.__desktopBridge__) return;
  var pending = {};
  var seq = 0;
  window.__desktopBridge__ = {
    call: function(method, req){
      return new Promise(function(resolve, reject){
        var id = ++seq;
        pending[id] = {resolve: resolve, reject: reject};
        window.chrome.webview.postMessage({id: id, method: method, req: req || {}});
      });
    },
    onEvent: function(handler){ window.__desktopBridge__._evt = handler; }
  };
  window.chrome.webview.addEventListener('message', function(e){
    var data = e.data;
    if (!data) return;
    if (data.type === 'event') {
      if (window.__desktopBridge__._evt) window.__desktopBridge__._evt(data.event, data.payload);
      return;
    }
    var p = pending[data.id];
    if (!p) return;
    delete pending[data.id];
    if (data.ok) p.resolve(data.result); else p.reject(new Error(data.error || 'rpc error'));
  });
})();`
