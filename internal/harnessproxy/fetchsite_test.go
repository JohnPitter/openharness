package harnessproxy

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
)

// fenceHarness mimics alpha.3's fence: any `Sec-Fetch-Site: cross-site`
// is 403, whatever the route. It records what it received.
type fenceHarness struct {
	mu   sync.Mutex
	seen []string
}

func (f *fenceHarness) start(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("token") == launch {
			http.SetCookie(w, &http.Cookie{Name: "dsh-auth-test", Value: "signed", Path: "/"})
			http.Redirect(w, r, "./", http.StatusFound)
			return
		}
		f.mu.Lock()
		f.seen = append(f.seen, r.Method+" "+r.URL.Path+" site="+r.Header.Get("Sec-Fetch-Site"))
		f.mu.Unlock()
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
	t.Cleanup(srv.Close)
	return srv
}

func send(t *testing.T, method, raw string, headers map[string]string) int {
	t.Helper()
	req, _ := http.NewRequest(method, raw, nil)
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

func wsUpgrade(t *testing.T, host, path, site string) int {
	t.Helper()
	conn, err := net.Dial("tcp", host)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_, _ = io.WriteString(conn, "GET "+path+" HTTP/1.1\r\nHost: "+host+
		"\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ=="+
		"\r\nSec-Fetch-Site: "+site+"\r\nSec-Fetch-Mode: websocket\r\nSec-Fetch-Dest: websocket\r\n\r\n")
	res, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode
}

// The Wails page navigates its iframe cross-site to the proxy; only that safe
// navigation is relabelled, every other cross-site request keeps its marker.
func TestLocalRelabelsOnlyCrossSiteSafeNavigations(t *testing.T) {
	var f fenceHarness
	backend := f.start(t)
	l, err := StartLocal(backend.URL + "/?token=" + launch)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(l.Close)
	parsed, _ := url.Parse(l.URL)

	cases := []struct {
		name, method, path string
		headers           map[string]string
		want              int
	}{
		{"iframe navigation", http.MethodGet, "", map[string]string{"Sec-Fetch-Site": "cross-site", "Sec-Fetch-Mode": "navigate", "Sec-Fetch-Dest": "iframe"}, 200},
		{"HEAD navigation", http.MethodHead, "", map[string]string{"Sec-Fetch-Site": "cross-site", "Sec-Fetch-Mode": "navigate"}, 200},
		{"same-origin subresource", http.MethodGet, "assets/a.js", map[string]string{"Sec-Fetch-Site": "same-origin", "Sec-Fetch-Mode": "no-cors"}, 200},
		{"no fetch metadata", http.MethodGet, "api/x", nil, 200},
		{"cross-site fetch", http.MethodGet, "api/x", map[string]string{"Sec-Fetch-Site": "cross-site", "Sec-Fetch-Mode": "cors"}, 403},
		{"cross-site no-cors", http.MethodGet, "api/x", map[string]string{"Sec-Fetch-Site": "cross-site", "Sec-Fetch-Mode": "no-cors"}, 403},
		{"cross-site form POST", http.MethodPost, "dsh-llm-pi-ai/oauth/logout", map[string]string{"Sec-Fetch-Site": "cross-site", "Sec-Fetch-Mode": "navigate"}, 403},
	}
	for _, c := range cases {
		if got := send(t, c.method, l.URL+c.path, c.headers); got != c.want {
			t.Errorf("%s: HTTP %d, want %d", c.name, got, c.want)
		}
	}
	if got := wsUpgrade(t, parsed.Host, l.prefix+"/api/remote.mux", "same-origin"); got != http.StatusSwitchingProtocols {
		t.Errorf("same-origin WebSocket: HTTP %d, want 101", got)
	}
	if got := wsUpgrade(t, parsed.Host, l.prefix+"/api/remote.mux", "cross-site"); got != http.StatusForbidden {
		t.Errorf("cross-site WebSocket: HTTP %d, want 403", got)
	}
	// The relabelling never opens the secret prefix or the Host fence.
	if got := send(t, http.MethodGet, "http://"+parsed.Host+"/", map[string]string{"Sec-Fetch-Site": "cross-site", "Sec-Fetch-Mode": "navigate"}); got != http.StatusNotFound {
		t.Errorf("navigation outside the prefix: HTTP %d, want 404", got)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if !strings.Contains(strings.Join(f.seen, "\n"), "GET / site=same-origin") {
		t.Errorf("navigation not relabelled: %v", f.seen)
	}
}

// Requests that never pass through the proxy keep the harness's own fence.
func TestDirectAccessIsNotRelabelled(t *testing.T) {
	var f fenceHarness
	backend := f.start(t)
	if got := send(t, http.MethodGet, backend.URL+"/", map[string]string{"Sec-Fetch-Site": "cross-site", "Sec-Fetch-Mode": "navigate"}); got != http.StatusForbidden {
		t.Fatalf("direct cross-site navigation: HTTP %d, want 403", got)
	}
}
