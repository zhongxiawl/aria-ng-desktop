package bridge

import (
	"context"
	"encoding/json"
	"testing"
)

func TestDispatchRegistered(t *testing.T) {
	b := New()
	b.Register("ping", func(_ context.Context, req json.RawMessage) (json.RawMessage, error) {
		return json.Marshal(map[string]any{"echo": string(req)})
	})

	out, err := b.Dispatch(context.Background(), "ping", json.RawMessage(`"hello"`))
	if err != nil {
		t.Fatalf("已注册方法应路由成功: %v", err)
	}
	var res map[string]string
	_ = json.Unmarshal(out, &res)
	if res["echo"] != `"hello"` {
		t.Errorf("回传应保留请求体, got %q", res["echo"])
	}
}

func TestDispatchUnknown(t *testing.T) {
	b := New()
	if _, err := b.Dispatch(context.Background(), "nope", nil); err == nil {
		t.Error("未注册方法应返回错误")
	}
}

func TestEmitNilEmitterIsNoop(t *testing.T) {
	b := New()
	// 未注入 Emitter 时不应 panic。
	b.Emit("core.ready", map[string]any{"v": "0.3.15"})
}

func TestEmitWithEmitter(t *testing.T) {
	b := New()
	var gotEvent string
	var gotPayload any
	b.Emitter = func(event string, payload any) {
		gotEvent, gotPayload = event, payload
	}
	b.Emit("core.ready", "ok")
	if gotEvent != "core.ready" || gotPayload != "ok" {
		t.Errorf("事件应送达 Emitter, got %q %v", gotEvent, gotPayload)
	}
}
