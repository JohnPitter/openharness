package harnessproxy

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

// TestLiveHarnessBehindLocal drives a real `dsh web` (its launch URL in
// OPENHARNESS_LIVE_HARNESS_URL) through StartLocal the way WebView2 does: the
// shell page (wails.localhost) navigates its iframe to the proxy, a cross-site
// navigation. Skipped unless the env var is set; scripts/live-proxy-check.mjs
// boots a staged runtime on a throwaway DSH_HOME and runs it.
func TestLiveHarnessBehindLocal(t *testing.T) {
	target := os.Getenv("OPENHARNESS_LIVE_HARNESS_URL")
	if target == "" {
		t.Skip("OPENHARNESS_LIVE_HARNESS_URL not set")
	}
	l, err := StartLocal(target)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(l.Close)

	do := func(method, path string, headers map[string]string) (int, string) {
		t.Helper()
		req, _ := http.NewRequest(method, l.URL+path, nil)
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

	iframe := map[string]string{"Sec-Fetch-Site": "cross-site", "Sec-Fetch-Mode": "navigate", "Sec-Fetch-Dest": "iframe"}
	code, body := do(http.MethodGet, "", iframe)
	t.Logf("cross-site iframe navigation to the index: HTTP %d, has <title>: %v", code, strings.Contains(body, "<title>"))
	if code != http.StatusOK || !strings.Contains(body, "<title>OpenHarness</title>") {
		t.Fatalf("iframe navigation: HTTP %d", code)
	}

	// Inside the iframe every subresource and API call is same-origin.
	if code, _ := do(http.MethodGet, "manifest.webmanifest", map[string]string{"Sec-Fetch-Site": "same-origin", "Sec-Fetch-Mode": "no-cors", "Sec-Fetch-Dest": "manifest"}); code != http.StatusOK {
		t.Fatalf("same-origin subresource: HTTP %d", code)
	}

	// The fence still refuses a cross-site request that is not a GET navigation.
	cors := map[string]string{"Sec-Fetch-Site": "cross-site", "Sec-Fetch-Mode": "cors", "Sec-Fetch-Dest": "empty"}
	if code, _ := do(http.MethodGet, "dsh-llm-pi-ai/oauth/status", cors); code != http.StatusForbidden {
		t.Fatalf("cross-site fetch: HTTP %d, want 403", code)
	}
	if code, _ := do(http.MethodPost, "dsh-llm-pi-ai/oauth/logout", iframe); code != http.StatusForbidden {
		t.Fatalf("cross-site POST navigation: HTTP %d, want 403", code)
	}

	// The page's WebSocket (same-origin inside the iframe) upgrades; a
	// cross-site one is still refused.
	parsed, _ := url.Parse(l.URL)
	if code := liveUpgrade(t, parsed.Host, l.prefix+"/api/remote.mux", "http://"+parsed.Host, "same-origin", ""); code != http.StatusSwitchingProtocols {
		t.Fatalf("same-origin WebSocket: HTTP %d, want 101", code)
	}
	if code := liveUpgrade(t, parsed.Host, l.prefix+"/api/remote.mux", "https://evil.example", "cross-site", ""); code != http.StatusForbidden {
		t.Fatalf("cross-site WebSocket: HTTP %d, want 403", code)
	}
}

// liveUpgrade sends a WebSocket handshake to host+path and returns the status.
func liveUpgrade(t *testing.T, host, path, origin, fetchSite, cookie string) int {
	t.Helper()
	conn, err := net.DialTimeout("tcp", host, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	req := "GET " + path + " HTTP/1.1\r\nHost: " + host +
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
