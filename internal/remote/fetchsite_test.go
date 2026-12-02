package remote

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

// A Remote link opened from another site is a cross-site navigation; behind
// the access cookie it reaches the harness, while cross-site fetches and
// WebSockets keep alpha.3's refusal.
func TestRemoteRelabelsOnlyCrossSiteSafeNavigations(t *testing.T) {
	stubTunnel(t)
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if r.Header.Get("Upgrade") == "websocket" {
			conn, buf, _ := w.(http.Hijacker).Hijack()
			defer conn.Close()
			_, _ = buf.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\n")
			_ = buf.Flush()
			return
		}
		_, _ = io.WriteString(w, "ok")
	}))
	t.Cleanup(backend.Close)
	var s Server
	access, err := s.Start(backend.URL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Stop)
	parsed, _ := url.Parse(access.URL)
	base := parsed.Scheme + "://" + parsed.Host
	cookie := cookieName + "=" + s.token

	send := func(method, path, cookie string, headers map[string]string) int {
		req, _ := http.NewRequest(method, base+path, nil)
		if cookie != "" {
			req.Header.Set("Cookie", cookie)
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		return res.StatusCode
	}
	nav := map[string]string{"Sec-Fetch-Site": "cross-site", "Sec-Fetch-Mode": "navigate", "Sec-Fetch-Dest": "document"}
	if got := send(http.MethodGet, "/", cookie, nav); got != http.StatusOK {
		t.Errorf("cross-site navigation with the cookie: HTTP %d, want 200", got)
	}
	if got := send(http.MethodGet, "/", "", nav); got != http.StatusUnauthorized {
		t.Errorf("cross-site navigation without the cookie: HTTP %d, want 401", got)
	}
	if got := send(http.MethodGet, "/api/x", cookie, map[string]string{"Sec-Fetch-Site": "cross-site", "Sec-Fetch-Mode": "cors"}); got != http.StatusForbidden {
		t.Errorf("cross-site fetch: HTTP %d, want 403", got)
	}
	if got := send(http.MethodPost, "/api/x", cookie, nav); got != http.StatusForbidden {
		t.Errorf("cross-site form POST: HTTP %d, want 403", got)
	}
	if got := upgrade(t, parsed.Host, base, "same-origin", cookie); got != http.StatusSwitchingProtocols {
		t.Errorf("same-origin WebSocket: HTTP %d, want 101", got)
	}
	if got := upgrade(t, parsed.Host, "https://evil.example", "cross-site", cookie); got != http.StatusForbidden {
		t.Errorf("cross-site WebSocket: HTTP %d, want 403", got)
	}
	if got := upgrade(t, parsed.Host, base, "same-origin", ""); got != http.StatusUnauthorized {
		t.Errorf("WebSocket without the cookie: HTTP %d, want 401", got)
	}
}
