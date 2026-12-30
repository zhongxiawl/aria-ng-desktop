package rpc

import (
	"reflect"
	"testing"
)

func TestWithAuthInjectsToken(t *testing.T) {
	c := New("http://127.0.0.1:6800/jsonrpc", "secret123")
	got := c.withAuth("aria2.tellActive", nil)
	if len(got) != 1 || got[0] != "token:secret123" {
		t.Errorf("非 system 方法应注入 token 首参, got %v", got)
	}
}

func TestWithAuthSkipsSystem(t *testing.T) {
	c := New("http://127.0.0.1:6800/jsonrpc", "secret123")
	params := []any{"a", "b"}
	got := c.withAuth("system.listMethods", params)
	if !reflect.DeepEqual(got, params) {
		t.Errorf("system.* 方法不应注入 token, got %v", got)
	}
}

func TestWithAuthNoSecret(t *testing.T) {
	c := New("http://127.0.0.1:6800/jsonrpc", "")
	params := []any{"x"}
	got := c.withAuth("aria2.addUri", params)
	if !reflect.DeepEqual(got, params) {
		t.Errorf("空 secret 不应注入 token, got %v", got)
	}
}

func TestFillMulticallTokens(t *testing.T) {
	c := New("http://127.0.0.1:6800/jsonrpc", "tok")
	calls := []MulticallCall{
		{MethodName: "aria2.addUri", Params: []any{"uri"}},
		{MethodName: "aria2.tellStatus", Params: []any{"gid"}},
	}
	c.fillMulticallTokens(calls)
	for i, call := range calls {
		if len(call.Params) < 1 || call.Params[0] != "token:tok" {
			t.Errorf("子调用 %d 首参应为 token:tok, got %v", i, call.Params)
		}
	}
}

func TestFillMulticallTokensNoSecret(t *testing.T) {
	c := New("http://127.0.0.1:6800/jsonrpc", "")
	calls := []MulticallCall{{MethodName: "aria2.addUri", Params: []any{"uri"}}}
	c.fillMulticallTokens(calls)
	if calls[0].Params[0] != "uri" {
		t.Errorf("空 secret 不应改写子调用 params, got %v", calls[0].Params)
	}
}
