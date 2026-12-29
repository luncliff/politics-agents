package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
	"github.com/luncliff/politics-agents/cmd/internal/archive"
)

func TestMinutes(t *testing.T) {
	if os.Getenv("TEST_BROWSER") != "1" {
		t.Skip("set TEST_BROWSER=1 with Chrome installed")
	}
	t.Chdir(t.TempDir())
	text := strings.Repeat("회의록 본문 ", 30)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<div id="canvas">` + text + `</div>`))
	}))
	defer server.Close()
	ctx, cancel := chromedp.NewContext(context.Background())
	defer cancel()
	if err := collect(ctx, server.URL+"/", "abc"); err != nil {
		t.Fatal(err)
	}
	path := "보관함/다운로드/www.sncouncil.go.kr/abc.txt"
	m, err := archive.Read(path)
	if err != nil || m.URL != server.URL+"/" {
		t.Fatalf("metadata: %+v %v", m, err)
	}
	if err := archive.Store(path, m.URL, strings.NewReader("changed")); err == nil {
		t.Fatal("accepted a changed original")
	}
	data, err := os.ReadFile(path)
	if err != nil || strings.TrimSpace(string(data)) != strings.TrimSpace(text) {
		t.Fatalf("original: %q %v", data, err)
	}
}
