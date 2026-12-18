package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
)

const testWebToken = "0123456789abcdef0123456789abcdef"

func guardedOK(addr string) http.Handler {
	return newWebGuard(testWebToken, addr).wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
}

func serveGuard(t *testing.T, h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	t.Helper()

	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	return w
}

func TestWebGuardRejectsMissingToken(t *testing.T) {
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://127.0.0.1:8080/api/recent", nil)
	if w := serveGuard(t, guardedOK(defaultWebAddr), r); w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", w.Code)
	}
}

func TestWebGuardRejectsWrongToken(t *testing.T) {
	h := guardedOK(defaultWebAddr)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://127.0.0.1:8080/?token=wrong", nil)
	if w := serveGuard(t, h, r); w.Code != http.StatusUnauthorized {
		t.Fatalf("query: status = %d, want 401", w.Code)
	}

	r = httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://127.0.0.1:8080/api/recent", nil)
	r.AddCookie(&http.Cookie{Name: webTokenCookie, Value: "wrong"})

	if w := serveGuard(t, h, r); w.Code != http.StatusUnauthorized {
		t.Fatalf("cookie: status = %d, want 401", w.Code)
	}
}

// The URL token is traded for a strict HttpOnly cookie and stripped from the URL.
func TestWebGuardTokenURLSetsCookieAndRedirects(t *testing.T) {
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet,
		"http://127.0.0.1:8080/?token="+testWebToken+"&x=1", nil)
	w := serveGuard(t, guardedOK(defaultWebAddr), r)

	if w.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want 303", w.Code)
	}

	if loc := w.Header().Get("Location"); loc != "/?x=1" {
		t.Fatalf("Location = %q, want /?x=1", loc)
	}

	cookies := w.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("got %d cookies, want 1", len(cookies))
	}

	c := cookies[0]
	if c.Name != webTokenCookie || c.Value != testWebToken || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode {
		t.Fatalf("cookie = %+v, want HttpOnly SameSite=Strict token cookie", c)
	}
}

func TestWebGuardAcceptsCookieAndBearer(t *testing.T) {
	h := guardedOK(defaultWebAddr)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://127.0.0.1:8080/api/recent", nil)
	r.AddCookie(&http.Cookie{Name: webTokenCookie, Value: testWebToken})

	if w := serveGuard(t, h, r); w.Code != http.StatusOK {
		t.Fatalf("cookie: status = %d, want 200", w.Code)
	}

	r = httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://127.0.0.1:8080/api/recent", nil)
	r.Header.Set("Authorization", "Bearer "+testWebToken)

	if w := serveGuard(t, h, r); w.Code != http.StatusOK {
		t.Fatalf("bearer: status = %d, want 200", w.Code)
	}
}

// A request from another site is refused even with a valid credential.
func TestWebGuardRejectsCrossOrigin(t *testing.T) {
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "http://127.0.0.1:8080/api/files/open", nil)
	r.AddCookie(&http.Cookie{Name: webTokenCookie, Value: testWebToken})
	r.Header.Set("Origin", "https://evil.example")

	w := serveGuard(t, guardedOK(defaultWebAddr), r)
	if w.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", w.Code)
	}

	if got := w.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("Access-Control-Allow-Origin = %q, want none", got)
	}
}

func TestWebGuardAcceptsSameOrigin(t *testing.T) {
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "http://127.0.0.1:8080/api/files/open", nil)
	r.AddCookie(&http.Cookie{Name: webTokenCookie, Value: testWebToken})
	r.Header.Set("Origin", "http://127.0.0.1:8080")

	if w := serveGuard(t, guardedOK(defaultWebAddr), r); w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
}

// DNS rebinding: a foreign hostname pointed at 127.0.0.1 must be refused.
func TestWebGuardHostAllowList(t *testing.T) {
	cases := []struct {
		addr, host string
		ok         bool
	}{
		{defaultWebAddr, "127.0.0.1:8080", true},
		{defaultWebAddr, "localhost:8080", true},
		{defaultWebAddr, "[::1]:8080", true},
		{":8080", "192.168.1.10:8080", true},
		{defaultWebAddr, "rebind.attacker.example:8080", false},
		{"logs.lan:8080", "logs.lan:8080", true},
		{"logs.lan:8080", "other.lan:8080", false},
	}

	for _, tc := range cases {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/version", nil)
		r.Host = tc.host
		r.Header.Set("Authorization", "Bearer "+testWebToken)

		w := serveGuard(t, guardedOK(tc.addr), r)
		if got := w.Code == http.StatusOK; got != tc.ok {
			t.Errorf("addr %q host %q: status %d, want ok=%v", tc.addr, tc.host, w.Code, tc.ok)
		}
	}
}

// The event stream refuses a browser handshake from another origin.
func TestHandleWSRejectsCrossOrigin(t *testing.T) {
	api := &webAPI{app: &App{hub: NewEventHub()}}

	srv := httptest.NewServer(http.HandlerFunc(api.handleWS))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	hdr := http.Header{"Origin": []string{"https://evil.example"}}

	conn, resp, err := websocket.DefaultDialer.Dial(wsURL, hdr)
	if resp != nil {
		_ = resp.Body.Close()
	}

	if err == nil {
		_ = conn.Close()
		t.Fatal("cross-origin WebSocket handshake succeeded, want refusal")
	}
}

func TestNewWebTokenRandomAndEnv(t *testing.T) {
	t.Setenv(webTokenEnv, "")

	a, err := newWebToken()
	if err != nil {
		t.Fatal(err)
	}

	b, _ := newWebToken()
	if len(a) != 64 || a == b {
		t.Fatalf("tokens %q %q: want two distinct 64-hex tokens", a, b)
	}

	t.Setenv(webTokenEnv, "short")

	if _, err := newWebToken(); err == nil {
		t.Fatal("short env token accepted, want error")
	}

	t.Setenv(webTokenEnv, testWebToken)

	if got, _ := newWebToken(); got != testWebToken {
		t.Fatalf("token = %q, want env value", got)
	}
}

func TestWebDisplayURLAndLoopback(t *testing.T) {
	if got := webDisplayURL(":8080", "t"); got != "http://127.0.0.1:8080/?token=t" {
		t.Errorf("webDisplayURL(:8080) = %q", got)
	}

	if !isLoopbackAddr(defaultWebAddr) || !isLoopbackAddr("localhost:9000") {
		t.Error("loopback addr reported as exposed")
	}

	if isLoopbackAddr(":8080") || isLoopbackAddr("0.0.0.0:8080") {
		t.Error("wildcard addr reported as loopback")
	}
}
