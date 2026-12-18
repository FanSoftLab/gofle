package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
)

// Web-mode access control. The web API can open any local file and returns
// decrypted SSH/FTP credentials, so every request must prove it comes from the
// person who started the server:
//
//   - a random per-run token, given once in the URL printed at startup and
//     then kept in an HttpOnly SameSite=Strict cookie (so other sites cannot
//     send it), or sent as "Authorization: Bearer <token>" by scripts;
//   - a Host allow-list that blocks DNS rebinding;
//   - a same-origin check on the Origin header (no CORS is offered).

const (
	webTokenEnv    = "GOFLE_WEB_TOKEN"
	webTokenCookie = "gofle_token"
	webTokenParam  = "token"
	defaultWebAddr = "127.0.0.1:8080"
)

// newWebToken returns the token from GOFLE_WEB_TOKEN, or a random 256-bit one.
func newWebToken() (string, error) {
	if t := strings.TrimSpace(os.Getenv(webTokenEnv)); t != "" {
		if len(t) < 16 {
			return "", fmt.Errorf("%s must be at least 16 characters", webTokenEnv)
		}

		return t, nil
	}

	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}

	return hex.EncodeToString(b), nil
}

type webGuard struct {
	token string
	// bindHost is the host part of the listen address ("" for all interfaces).
	bindHost string
}

func newWebGuard(token, addr string) *webGuard {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}

	return &webGuard{token: token, bindHost: strings.Trim(host, "[]")}
}

// allowedHost blocks DNS rebinding: a rebinding attack needs a DNS name, so IP
// literals and localhost are safe; any other name must be the one in -web.
func (g *webGuard) allowedHost(hostport string) bool {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		host = hostport
	}

	host = strings.ToLower(strings.Trim(host, "[]"))
	if host == "" {
		return false
	}

	if net.ParseIP(host) != nil || host == "localhost" {
		return true
	}

	return g.bindHost != "" && strings.EqualFold(host, g.bindHost)
}

// sameOrigin accepts a missing Origin (non-browser clients, same-origin GETs)
// or one whose host equals the request Host.
func sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}

	u, err := url.Parse(origin)
	if err != nil {
		return false
	}

	return strings.EqualFold(u.Host, r.Host)
}

func (g *webGuard) tokenOK(candidate string) bool {
	return candidate != "" &&
		subtle.ConstantTimeCompare([]byte(candidate), []byte(g.token)) == 1
}

func (g *webGuard) authenticated(r *http.Request) bool {
	if c, err := r.Cookie(webTokenCookie); err == nil && g.tokenOK(c.Value) {
		return true
	}

	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
		return g.tokenOK(strings.TrimPrefix(h, "Bearer "))
	}

	return false
}

func (g *webGuard) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !g.allowedHost(r.Host) {
			http.Error(w, "host not allowed", http.StatusMisdirectedRequest)
			return
		}

		if !sameOrigin(r) {
			http.Error(w, "cross-origin request refused", http.StatusForbidden)
			return
		}

		// First visit: trade the URL token for a cookie, then drop the token
		// from the address bar so it does not stay in history or Referer.
		if q := r.URL.Query(); q.Has(webTokenParam) {
			if !g.tokenOK(q.Get(webTokenParam)) {
				http.Error(w, "invalid token", http.StatusUnauthorized)
				return
			}

			http.SetCookie(w, &http.Cookie{
				Name:     webTokenCookie,
				Value:    g.token,
				Path:     "/",
				HttpOnly: true,
				SameSite: http.SameSiteStrictMode,
				Secure:   r.TLS != nil,
			})

			q.Del(webTokenParam)
			clean := *r.URL
			clean.RawQuery = q.Encode()
			http.Redirect(w, r, clean.RequestURI(), http.StatusSeeOther)

			return
		}

		if !g.authenticated(r) {
			http.Error(w, "unauthorized: open the URL with ?token=... printed by GoFLE at startup",
				http.StatusUnauthorized)

			return
		}

		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

// isLoopbackAddr reports whether the listen address is reachable only from
// this machine.
func isLoopbackAddr(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}

	host = strings.Trim(host, "[]")
	if host == "localhost" {
		return true
	}

	ip := net.ParseIP(host)

	return ip != nil && ip.IsLoopback()
}

// webDisplayURL is the address to print for the user to open.
func webDisplayURL(addr, token string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		host, port = addr, "8080"
	}

	host = strings.Trim(host, "[]")
	if ip := net.ParseIP(host); host == "" || (ip != nil && ip.IsUnspecified()) {
		host = "127.0.0.1"
	}

	return fmt.Sprintf("http://%s/?%s=%s", net.JoinHostPort(host, port), webTokenParam, token)
}
