package proxy

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProxyForwardsBodyAndStatus(t *testing.T) {
	// 上游回显收到的请求体与内容类型，便于核对代理原样转发。
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
	}))
	defer upstream.Close()

	p := New(upstream.URL)
	req := httptest.NewRequest(http.MethodPost, "/jsonrpc", strings.NewReader(`{"method":"aria2.getVersion"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	p.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("状态码应透传上游 200, got %d", rec.Code)
	}
	got := rec.Body.String()
	if !strings.Contains(got, "aria2.getVersion") {
		t.Errorf("上游未收到转发 body, got %q", got)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type 应沿用上游, got %q", ct)
	}
}

func TestProxyUpstreamDownReturns502(t *testing.T) {
	// 指向一个未监听地址，连接应被拒绝并转为 502，而不是挂起。
	p := New("http://127.0.0.1:1/jsonrpc")
	req := httptest.NewRequest(http.MethodPost, "/jsonrpc", strings.NewReader(`{}`))
	rec := httptest.NewRecorder()

	p.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusBadGateway {
		t.Fatalf("上游不可达应返回 502, got %d", rec.Code)
	}
}
