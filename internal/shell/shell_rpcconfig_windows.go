//go:build windows

package shell

import (
	"encoding/base64"
	"encoding/json"
	"strconv"
)

// defaultOptionsJSON 与上游 AriaNg 1.3.15 ariaNgDefaultOptions 对齐的全量默认值。
// 以 JSON 常量承载：注入脚本必须带全量默认字段，否则读到残缺对象不再补默认、主区静默不编译。
const defaultOptionsJSON = `{
  "language": "zh_Hans",
  "title": "${downspeed}, ${upspeed} - ${title}",
  "titleRefreshInterval": 5000,
  "browserNotification": false,
  "browserNotificationSound": true,
  "browserNotificationFrequency": "unlimited",
  "rpcAlias": "",
  "rpcHost": "",
  "rpcPort": "6800",
  "rpcInterface": "jsonrpc",
  "protocol": "http",
  "httpMethod": "POST",
  "rpcRequestHeaders": "",
  "settingHistory": {},
  "extendRpcServers": [],
  "webSocketReconnectInterval": 5000,
  "globalStatRefreshInterval": 1000,
  "downloadTaskRefreshInterval": 1000,
  "keyboardShortcuts": true,
  "swipeGesture": true,
  "dragAndDropTasks": true,
  "rpcListDisplayOrder": "recentlyUsed",
  "afterCreatingNewTask": "task-list",
  "removeOldTaskAfterRetrying": false,
  "confirmTaskRemoval": true,
  "includePrefixWhenCopyingFromTaskDetails": true,
  "showPiecesInfoInTaskDetailPage": "le10240",
  "afterRetryingTask": "task-list-downloading",
  "taskListIndependentDisplayOrder": false,
  "displayOrder": "default:asc",
  "waitingTaskListPageDisplayOrder": "default:asc",
  "stoppedTaskListPageDisplayOrder": "default:asc",
  "fileListDisplayOrder": "default:asc",
  "peerListDisplayOrder": "default:asc"
}`

// rpcConfigScript 生成在页面加载前写入 AriaNg 默认 RPC 配置的脚本。
func rpcConfigScript(cfg RPCConfig) string {
	host, port, iface, proto := parseEndpoint(cfg.Endpoint)
	secret := base64.StdEncoding.EncodeToString([]byte(cfg.Secret))

	var opts map[string]any
	_ = json.Unmarshal([]byte(defaultOptionsJSON), &opts)

	opts["rpcHost"] = host
	opts["rpcPort"] = strconv.Itoa(port)
	opts["rpcInterface"] = iface
	opts["protocol"] = proto
	opts["httpMethod"] = "POST"
	opts["rpcAlias"] = "本地内核"
	opts["rpcRequestHeaders"] = ""

	defaultSecret := secret
	optionsJSON, _ := json.Marshal(opts)

	return `(function(){
  var options = ` + string(optionsJSON) + `;
  var defaultSecret = "` + defaultSecret + `";
  var keys = ["AriaNg.Options", "Options"];
  function read(k){ try { return JSON.parse(localStorage.getItem(k) || '{}'); } catch(e){ return {}; } }
  keys.forEach(function(k){
    var cur = read(k);
    Object.assign(cur, options);
    if(cur.secret === undefined){ cur.secret = defaultSecret; }
    localStorage.setItem(k, JSON.stringify(cur));
  });
})();`
}
