package internalhttp

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientIPIggnoresForwardedHeader(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/hello", nil)
	req.RemoteAddr = "192.0.2.10:4321"
	req.Header.Set("X-Forwarded-For", "203.0.113.99")

	if got := clientIP(req); got != "192.0.2.10" {
		t.Fatalf("clientIP = %q, want socket address 192.0.2.10", got)
	}
}
