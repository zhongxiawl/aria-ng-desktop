package rpc

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/gorilla/websocket"
)

// notification 内核经 WebSocket 推送的事件帧。
type notification struct {
	Method string            `json:"method"`
	Params []json.RawMessage `json:"params"`
}

// ListenNotifications 连接内核 WebSocket，持续接收下载事件。
// 回调 event 为方法名（如 aria2.onDownloadComplete），payload 为该事件原始参数首项。
// 返回后随 ctx 取消而退出。
func (c *Client) ListenNotifications(ctx context.Context, h func(event string, payload json.RawMessage)) error {
	wsURL := strings.Replace(strings.Replace(c.endpoint, "http://", "ws://", 1), "https://", "wss://", 1)

	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		return err
	}
	c.mu.Lock()
	c.wsConn = conn
	c.mu.Unlock()
	defer conn.Close()

	errCh := make(chan error, 1)
	go func() {
		for {
			_, msg, err := conn.ReadMessage()
			if err != nil {
				errCh <- err
				return
			}
			var n notification
			if err := json.Unmarshal(msg, &n); err != nil {
				continue
			}
			var payload json.RawMessage
			if len(n.Params) > 0 {
				payload = n.Params[0]
			}
			if h != nil {
				h(n.Method, payload)
			}
		}
	}()

	select {
	case <-ctx.Done():
		_ = conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
		return ctx.Err()
	case err := <-errCh:
		return err
	}
}
