package remote

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

// TestLiveHarnessBehindRemote drives a real `dsh web` (its launch URL in
// OPENHARNESS_LIVE_HARNESS_URL) through the Remote gate with the tunnel
// stubbed: a phone that opens the Remote link from another site arrives with
// a cross-site navigation. Skipped unless the env var is set;
// scripts/live-proxy-check.mjs boots a staged runtime and runs it.
func TestLiveHarnessBehindRemote(t *testing.T) {
	target := os.Getenv("OPENHARNESS_LIVE_HARNESS_URL")
	if target == "" {
		t.Skip("OPENHARNESS_LIVE_HARNESS_URL not set")
	}
	stubTunnel(t)
	var s Server
	access, err := s.Start(target)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Stop)
	parsed, _ := url.Parse(access.URL)
	base := parsed.Scheme + "://" + parsed.Host

	noRedirect := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := noRedirect.Get(access.URL)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	var cookie string
	for _, c := range res.Cookies() {
		if c.Name == cookieName {
			cookie = c.Name + "=" + c.Value
		}
	}
	if cookie == "" {
		t.Fatal("no access cookie")
	}

	do := func(method, path, cookie string, headers map[string]string) (int, string) {
		t.Helper()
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
		defer res.Body.Close()
		body, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(body)
	}

	nav := map[string]string{"Sec-Fetch-Site": "cross-site", "Sec-Fetch-Mode": "navigate", "Sec-Fetch-Dest": "document"}
	code, body := do(http.MethodGet, "/", cookie, nav)
	t.Logf("cross-site navigation through Remote: HTTP %d, has <title>: %v", code, strings.Contains(body, "<title>"))
	if code != http.StatusOK || !strings.Contains(body, "<title>OpenHarness</title>") {
		t.Fatalf("cross-site navigation: HTTP %d", code)
	}
	if code, _ := do(http.MethodGet, "/", "", nav); code != http.StatusUnauthorized {
		t.Fatalf("navigation without the access cookie: HTTP %d, want 401", code)
	}
	cors := map[string]string{"Sec-Fetch-Site": "cross-site", "Sec-Fetch-Mode": "cors", "Sec-Fetch-Dest": "empty"}
	if code, _ := do(http.MethodGet, "/dsh-llm-pi-ai/oauth/status", cookie, cors); code != http.StatusForbidden {
		t.Fatalf("cross-site fetch with the cookie: HTTP %d, want 403", code)
	}
	if code := upgrade(t, parsed.Host, base, "same-origin", cookie); code != http.StatusSwitchingProtocols {
		t.Fatalf("same-origin WebSocket: HTTP %d, want 101", code)
	}
	if code := upgrade(t, parsed.Host, "https://evil.example", "cross-site", cookie); code != http.StatusForbidden {
		t.Fatalf("cross-site WebSocket: HTTP %d, want 403", code)
	}
	if code := upgrade(t, parsed.Host, base, "same-origin", ""); code != http.StatusUnauthorized {
		t.Fatalf("WebSocket without the access cookie: HTTP %d, want 401", code)
	}
}

func upgrade(t *testing.T, host, origin, fetchSite, cookie string) int {
	t.Helper()
	conn, err := net.DialTimeout("tcp", host, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	req := "GET /api/remote.mux HTTP/1.1\r\nHost: " + host +
		"\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==" +
		"\r\nOrigin: " + origin + "\r\nSec-Fetch-Site: " + fetchSite + "\r\nSec-Fetch-Mode: websocket\r\nSec-Fetch-Dest: websocket"
	if cookie != "" {
		req += "\r\nCookie: " + cookie
	}
	_, _ = io.WriteString(conn, req+"\r\n\r\n")
	res, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode
}
