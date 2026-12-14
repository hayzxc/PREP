package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"inventaris-kantor.local/internal/platform"
	"inventaris-kantor.local/internal/platform/apitest"
)

func TestResponses_NoSniff(t *testing.T) {
	a := newApp(t)
	rec := apitest.Do(t, a.router, http.MethodGet, "/api/v1/me", nil)
	apitest.RequireStatus(t, rec, http.StatusUnauthorized)
	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q, want nosniff", got)
	}
}

func TestReadDeadline_SkipsUploadAndWebSocket(t *testing.T) {
	upload := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/files", nil)
	ws := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/ws", nil)
	ws.Header.Set("Connection", "Upgrade")
	ws.Header.Set("Upgrade", "websocket")
	login := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/auth/login", nil)
	fileMeta := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/files", nil)

	if !isLongLived(upload) || !isLongLived(ws) {
		t.Fatal("upload and websocket must not get the short read deadline")
	}
	if isLongLived(login) || isLongLived(fileMeta) {
		t.Fatal("ordinary requests must get the short read deadline")
	}
}

func TestTrustProxyExposed(t *testing.T) {
	cases := []struct {
		trust bool
		addr  string
		want  bool
	}{
		{false, "0.0.0.0:8080", false},
		{true, "127.0.0.1:8080", false},
		{true, "[::1]:8080", false},
		{true, "localhost:8080", false},
		{true, "0.0.0.0:8080", true},
		{true, ":8080", true},
		{true, "10.0.0.5:8080", true},
	}
	for _, tc := range cases {
		got := trustProxyExposed(platform.Config{TrustProxy: tc.trust, ListenAddr: tc.addr})
		if got != tc.want {
			t.Errorf("trustProxyExposed(trust=%v, %q) = %v, want %v", tc.trust, tc.addr, got, tc.want)
		}
	}
}
