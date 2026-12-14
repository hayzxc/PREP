package platform_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"inventaris-kantor.local/internal/platform"
)

func TestClientIP(t *testing.T) {
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	req.RemoteAddr = "10.0.0.5:4321"
	req.Header.Add("X-Forwarded-For", "1.1.1.1, 203.0.113.9")

	if got := platform.ClientIP(req, false); got != "10.0.0.5" {
		t.Fatalf("untrusted = %q, want remote address", got)
	}
	if got := platform.ClientIP(req, true); got != "203.0.113.9" {
		t.Fatalf("trusted = %q, want last forwarded address", got)
	}
	req.Header.Set("X-Forwarded-For", "not-an-ip")
	if got := platform.ClientIP(req, true); got != "10.0.0.5" {
		t.Fatalf("invalid header = %q, want remote address", got)
	}
}
