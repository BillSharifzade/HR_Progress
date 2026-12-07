package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5/middleware"
)

func TestClientIPIsAlwaysValidInet(t *testing.T) {
	cases := []struct {
		name, remote, xff, want string
	}{
		{"direct connection keeps no port", "10.0.0.5:51234", "", "10.0.0.5"},
		{"ipv6 with port", "[::1]:8080", "", "::1"},
		{"proxy-reported client", "172.18.0.3:40000", "203.0.113.7", "203.0.113.7"},
		{"forwarded chain takes the client", "172.18.0.3:40000", "203.0.113.7, 172.18.0.2", "203.0.113.7"},
		{"garbage becomes empty (NULL)", "not-an-ip", "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got string
			h := middleware.RealIP(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				got = clientIP(r)
			}))
			req := httptest.NewRequest(http.MethodPost, "/auth/login", nil)
			req.RemoteAddr = c.remote
			if c.xff != "" {
				req.Header.Set("X-Forwarded-For", c.xff)
			}
			h.ServeHTTP(httptest.NewRecorder(), req)
			if got != c.want {
				t.Errorf("clientIP = %q, want %q", got, c.want)
			}
		})
	}
}
