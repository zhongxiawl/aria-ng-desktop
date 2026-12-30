package webserver

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeDir(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestNewServesIndex(t *testing.T) {
	dir := t.TempDir()
	writeDir(t, dir, "index.html", "<html>ok</html>")

	s, err := New(dir)
	if err != nil {
		t.Fatalf("合法目录应启动成功: %v", err)
	}
	defer s.Close(context.Background())

	if !strings.HasPrefix(s.BaseURL(), "http://127.0.0.1:") {
		t.Errorf("BaseURL 应为回环 HTTP 地址, got %q", s.BaseURL())
	}

	resp, err := http.Get(s.BaseURL())
	if err != nil {
		t.Fatalf("入口可达: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("根路径应 200, got %d", resp.StatusCode)
	}
}

func TestNewMissingDir(t *testing.T) {
	if _, err := New(filepath.Join(t.TempDir(), "nope")); err == nil {
		t.Error("目录缺失应返回明确错误")
	}
}

func TestNewMissingIndex(t *testing.T) {
	dir := t.TempDir()
	writeDir(t, dir, "other.html", "<html>x</html>")
	if _, err := New(dir); err == nil {
		t.Error("index.html 缺失应返回明确错误")
	}
}

func TestCloseDoesNotHang(t *testing.T) {
	dir := t.TempDir()
	writeDir(t, dir, "index.html", "<html>ok</html>")
	s, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := s.Close(ctx); err != nil {
		t.Errorf("关闭不应报错: %v", err)
	}
}
