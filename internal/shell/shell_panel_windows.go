//go:build windows

package shell

// corePanelScript 把「内核管理」作为侧边栏菜单并入系统设置分组；点击后在右侧主区
// 渲染独立的内核管理页面。仅在 WebView2 壳内挂载；浏览器对照忽略。
const corePanelScript = `(function(){
  function ready(fn){
    if(document.readyState==='loading'){ document.addEventListener('DOMContentLoaded', fn); } else { fn(); }
  }
  ready(function(){
    if(!(window.chrome && window.chrome.webview)) return;
    var bridge = window.__desktopBridge__;
    if(!bridge) return;

    var css = document.createElement('style');
    css.textContent =
      '.ngd-core-menu.active>a{color:#2f6fed}'
      + '.ngd-core-page{padding:24px 28px;}'
      + '.ngd-page-inner{max-width:1080px;margin:0 auto;}'
      + '.ngd-page-head h2{font-size:20px;margin:0 0 6px;font-weight:600;}'
      + '.ngd-sub{color:#888;font-size:13px;margin:0 0 20px;line-height:1.6;}'
      + '.ngd-grid{display:grid;grid-template-columns:repeat(auto-fill,minmax(300px,1fr));gap:16px;}'
      + '.ngd-card{border:1px solid rgba(128,128,128,.18);border-radius:12px;padding:18px 20px;background:rgba(128,128,128,.05);}'
      + '.ngd-card-title{font-weight:600;font-size:14px;margin-bottom:12px;display:flex;align-items:center;gap:6px;}'
      + '.ngd-core-head{display:flex;align-items:center;gap:8px;margin-bottom:6px;flex-wrap:wrap;}'
      + '.ngd-name{font-weight:600;font-size:15px;}'
      + '.ngd-desc{color:#888;font-size:12px;margin-bottom:10px;line-height:1.5;}'
      + '.ngd-caps{margin-bottom:10px;}'
      + '.ngd-chip{display:inline-block;background:rgba(128,128,128,.14);border-radius:4px;padding:1px 6px;font-size:11px;margin:2px 4px 2px 0;}'
      + '.ngd-ver{font-size:12px;color:#888;margin:4px 0 12px;}'
      + '.ngd-ver b{color:#2f6fed;}'
      + '.ngd-act{display:flex;gap:8px;flex-wrap:wrap;}'
      + '.ngd-act button{background:#2f6fed;color:#fff;border:0;border-radius:6px;padding:6px 12px;cursor:pointer;font-size:12px;}'
      + '.ngd-act button.ngd-ghost{background:rgba(128,128,128,.18);color:inherit;}'
      + '.ngd-act button:disabled{opacity:.6;}'
      + '.ngd-badge{font-size:11px;border-radius:4px;padding:1px 6px;}'
      + '.ngd-badge.run{background:#e6f7e6;color:#21a321}.ngd-badge.sel{background:#e8f0fe;color:#2f6fed}'
      + '.ngd-badge.ins{background:#f0f0f0;color:#666}.ngd-badge.off{background:#fbeaea;color:#c0392b}'
      + '.ngd-badge.up{background:#fff4e5;color:#e8890c}'
      + '.ngd-rpc-row{font-size:13px;margin:6px 0;word-break:break-all;}'
      + '.ngd-rpc-row code{background:rgba(128,128,128,.14);border-radius:4px;padding:1px 6px;}'
      + '.ngd-copy{margin-left:6px;cursor:pointer;color:#2f6fed;}'
      + '.ngd-note{color:#999;font-size:12px;margin:8px 0;line-height:1.6;}'
      + '.ngd-rpc-card{margin-bottom:16px;}';
    document.head.appendChild(css);

    var menu = document.createElement('li');
    menu.className = 'treeview ngd-core-menu';
    menu.id = 'ngd-core-menu';
    menu.innerHTML = '<a href="javascript:void(0)"><i class="fa fa-microchip"></i> <span>内核管理</span></a>';

    var page = document.createElement('div');
    page.id = 'ngd-core-page';
    page.className = 'ngd-core-page';
    page.style.display = 'none';
    page.innerHTML =
      '<div class="ngd-page-inner">'
      + '<div class="ngd-page-head"><h2><i class="fa fa-microchip"></i> 内核管理</h2>'
      + '<p class="ngd-sub">在 aria2 原版 / aria2-next / aria2-rust 之间切换内核，查看版本与能力；下方 RPC 信息供外部浏览器扩展或脚本接入。</p></div>'
      + '<div id="ngd-page-body"><div class="ngd-note">加载中…</div></div>'
      + '</div>';

    function mount(){
      var sb = document.getElementById('siderbar-menu');
      var cw = document.getElementById('content-wrapper');
      if(!sb || !cw) return false;
      if(!document.getElementById('ngd-core-menu')){
        var status = sb.querySelector('[data-href-match="/status"]');
        if(status){ sb.insertBefore(menu, status); } else { sb.appendChild(menu); }
      }
      if(!document.getElementById('ngd-core-page')){ cw.appendChild(page); }
      return true;
    }
    if(!mount()){
      var poll = setInterval(function(){ if(mount()) clearInterval(poll); }, 300);
    }

    function showCorePage(show){
      var body = document.getElementById('content-body');
      var p = document.getElementById('ngd-core-page');
      if(!p) return;
      p.style.display = show ? 'block' : 'none';
      if(body) body.style.display = show ? 'none' : '';
      menu.classList.toggle('active', show);
      if(show) refresh();
    }

    menu.querySelector('a').addEventListener('click', function(e){
      e.preventDefault(); e.stopPropagation();
      showCorePage(true);
    });

    document.addEventListener('click', function(e){
      var t = e.target;
      var a = t && t.closest ? t.closest('a[href]') : null;
      if(!a) return;
      if(menu.contains(a)) return;
      var href = a.getAttribute('href') || '';
      if(a.hasAttribute('data-href-match') || href.indexOf('#!') === 0){
        showCorePage(false);
      }
    }, true);

    function call(m, r){ return bridge.call(m, r || {}); }
    function esc(s){ return String(s==null?'':s).replace(/[&<>"]/g, function(c){ return {'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;'}[c]; }); }

    async function refresh(){
      var body = document.getElementById('ngd-page-body');
      if(!body) return;
      body.innerHTML = '<div class="ngd-note">加载中…</div>';
      var updates = null, cfg = null;
      try { updates = await call('core.updates', {}); } catch(e){ updates = null; }
      try { cfg = await call('config.get', {}); } catch(e){ cfg = null; }
      render((updates && updates.cores) || [], cfg || {});
    }

    function statusBadge(c){
      if(c.running) return '<span class="ngd-badge run">运行中</span>';
      if(c.selected) return '<span class="ngd-badge sel">已选用</span>';
      if(c.installed) return '<span class="ngd-badge ins">已安装</span>';
      return '<span class="ngd-badge off">未安装</span>';
    }

    function render(cores, cfg){
      var body = document.getElementById('ngd-page-body');
      if(!body) return;
      var html = '';

      var ep = cfg.rpcEndpoint || ('http://127.0.0.1:'+(cfg.rpcPort||6800)+'/jsonrpc');
      var sec = cfg.rpcSecret == null ? '' : cfg.rpcSecret;
      var authBtn = sec
        ? '<button class="ngd-ghost" data-secret-act="noAuth">本机免鉴权</button><button class="ngd-ghost" data-secret-act="regen">重新生成</button>'
        : '<button data-secret-act="regen">恢复密钥</button>';
      html += '<div class="ngd-card ngd-rpc-card">'
        + '<div class="ngd-card-title"><i class="fa fa-link"></i> RPC 连接（外部扩展填写）</div>'
        + '<div class="ngd-rpc-row">地址 <code>'+esc(ep)+'</code><span class="ngd-copy" data-copy="'+esc(ep)+'" title="复制"><i class="fa fa-copy"></i></span></div>'
        + '<div class="ngd-rpc-row">密钥 <code>'+(sec?esc(sec):'（免鉴权）')+'</code><span class="ngd-copy" data-copy="'+esc(sec)+'" title="复制"><i class="fa fa-copy"></i></span></div>'
        + '<div class="ngd-note">扩展接口选 JSON-RPC（POST）；密钥为空时本机直连。内核仅绑定 127.0.0.1。</div>'
        + '<div class="ngd-act">'+authBtn+'</div>'
        + '</div>';

      html += '<div class="ngd-grid">';
      cores.forEach(function(c){
        var badge = statusBadge(c);
        var ver = esc(c.currentVersion || '未知版本');
        var latest = c.latestTag ? esc(c.latestTag) : '';
        var verLine = '<div class="ngd-ver">当前 <b>'+ver+'</b>' + (latest ? ' · 最新 '+latest : '') + '</div>';
        var upBadge = c.updateAvailable ? '<span class="ngd-badge up">可更新</span>' : '';

        var btn = '';
        if(c.running){ btn = ''; }
        else if(!c.installed){
          btn = c.autoDownload ? '<button data-id="'+esc(c.id)+'" data-act="install"><i class="fa fa-download"></i> 下载</button>'
            : '<span class="ngd-note">需手动指定路径</span>';
        } else {
          btn = '<button data-id="'+esc(c.id)+'" data-act="switch"><i class="fa fa-check"></i> 切换</button>';
          if(c.updateAvailable){
            btn += '<button class="ngd-ghost" data-id="'+esc(c.id)+'" data-act="update"><i class="fa fa-refresh"></i> 更新到 '+latest+'</button>';
          }
        }
        var capLabel = {http:'HTTP', ftp:'FTP', sftp:'SFTP', bittorrent:'BT', metalink:'Metalink', ed2k:'eD2k', hls:'HLS'};
        var caps = (c.capabilities || []).map(function(x){ return '<span class="ngd-chip">'+esc(capLabel[x]||x)+'</span>'; }).join('');
        html += '<div class="ngd-card ngd-core">'
          + '<div class="ngd-core-head"><span class="ngd-name">'+esc(c.name)+'</span>'+badge+' '+upBadge+'</div>'
          + '<div class="ngd-desc">'+esc(c.description)+'</div>'
          + '<div class="ngd-caps">'+caps+'</div>'
          + verLine
          + '<div class="ngd-act">'+btn+'</div>'
          + '</div>';
      });
      html += '</div>';
      body.innerHTML = html;

      var btns = body.querySelectorAll('button[data-act]');
      for(var i=0;i<btns.length;i++){ btns[i].addEventListener('click', function(){ act(this); }); }
      var cp = body.querySelectorAll('.ngd-copy');
      for(var k=0;k<cp.length;k++){ cp[k].addEventListener('click', function(){ copyText(this.getAttribute('data-copy')); }); }
      var sa = body.querySelectorAll('[data-secret-act]');
      for(var m=0;m<sa.length;m++){ sa[m].addEventListener('click', function(){ setSecret(this.getAttribute('data-secret-act')); }); }
    }

    async function act(btn){
      var id = btn.getAttribute('data-id');
      var actn = btn.getAttribute('data-act');
      var old = btn.innerHTML;
      btn.disabled = true;
      btn.innerHTML = actn === 'install' ? '下载中…' : (actn === 'update' ? '更新中…' : '切换中…');
      try{
        if(actn === 'install'){
          await call('core.install', {id:id});
          await call('core.switch', {id:id});
        } else if(actn === 'update'){
          await call('core.update', {id:id});
        } else {
          await call('core.switch', {id:id});
        }
        await refresh();
      }catch(e){
        alert('操作失败: ' + e.message);
        btn.disabled = false; btn.innerHTML = old;
        refresh();
      }
    }

    async function setSecret(act){
      var payload = act === 'noAuth' ? {noAuth:true} : {regen:true};
      try{
        var res = await call('config.setSecret', payload);
        var plain = res && (res.secret !== undefined ? res.secret : (res.result && res.result.secret));
        if(plain == null) plain = '';
        var b64 = plain ? btoa(plain) : '';
        ['AriaNg.Options','Options'].forEach(function(k){
          var o = {};
          try{ o = JSON.parse(localStorage.getItem(k)||'{}'); }catch(e){}
          o.secret = b64;
          localStorage.setItem(k, JSON.stringify(o));
        });
        location.reload();
      }catch(e){
        alert('操作失败: ' + e.message);
      }
    }

    function copyText(txt){
      if(!txt) return;
      function fallback(){
        var ta = document.createElement('textarea');
        ta.value = txt; document.body.appendChild(ta); ta.select();
        try{ document.execCommand('copy'); }catch(e){}
        ta.remove();
      }
      if(navigator.clipboard && navigator.clipboard.writeText){
        navigator.clipboard.writeText(txt).then(function(){}, fallback);
      } else { fallback(); }
    }

    if(bridge.onEvent){
      bridge.onEvent(function(){
        var p = document.getElementById('ngd-core-page');
        if(p && p.style.display === 'block') refresh();
      });
    }
  });
})();`
