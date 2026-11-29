package http

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hdmavani/mailvault/internal/user"
)

// cookieRequest sends a request carrying only the session cookie, as the
// dashboard does
func (e *testEnv) cookieRequest(method, path string, cookie *http.Cookie, withHeader bool, body any) *httptest.ResponseRecorder {
	e.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		req.AddCookie(cookie)
	}
	if withHeader {
		req.Header.Set("X-Requested-With", "MailService")
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}

func sessionCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == "auth_token" {
			return c
		}
	}
	t.Fatalf("no session cookie in %v", rec.Header())
	return nil
}

func TestSessionCookie(t *testing.T) {
	e := newTestEnv(t)
	e.account("alice", user.RoleUser)

	rec := e.do(http.MethodPost, "/api/login", "", map[string]string{"username": "alice", "password": testPassword})
	if rec.Code != http.StatusOK {
		t.Fatalf("login = %d", rec.Code)
	}
	c := sessionCookie(t, rec)
	// Scripts in the page can't read it, other sites can't send it
	if !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Path != "/" || c.Value == "" {
		t.Fatalf("cookie = %+v", c)
	}
	// Plain HTTP here, so not Secure; over HTTPS it is (TestSecureCookieOverHTTPS)
	if c.Secure {
		t.Error("Secure on a plain HTTP request")
	}

	// Reads work with the cookie alone
	if got := e.cookieRequest(http.MethodGet, "/api/me", c, false, nil).Code; got != http.StatusOK {
		t.Fatalf("GET /api/me with cookie = %d", got)
	}
	// Changes also need the header a cross-site form can't send
	if got := e.cookieRequest(http.MethodPatch, "/api/me", c, false, map[string]string{"email": "a@b.test"}).Code; got != http.StatusForbidden {
		t.Errorf("PATCH without header = %d, want 403", got)
	}
	if got := e.cookieRequest(http.MethodPatch, "/api/me", c, true, map[string]string{"email": "a@b.test"}).Code; got != http.StatusOK {
		t.Errorf("PATCH with header = %d", got)
	}

	// An agent token in the cookie is refused: agents use the bearer header
	agent := e.newToken(e.login("alice", testPassword), "mail:read")
	if got := e.cookieRequest(http.MethodGet, "/api/me", &http.Cookie{Name: "auth_token", Value: agent}, false, nil).Code; got != http.StatusUnauthorized {
		t.Errorf("agent token as cookie = %d, want 401", got)
	}

	// Logging out clears it
	out := e.cookieRequest(http.MethodPost, "/api/logout", c, true, nil)
	if out.Code != http.StatusNoContent {
		t.Fatalf("logout = %d", out.Code)
	}
	if cleared := sessionCookie(t, out); cleared.MaxAge >= 0 || cleared.Value != "" {
		t.Errorf("logout cookie = %+v", cleared)
	}
}

func TestSecureCookieOverHTTPS(t *testing.T) {
	e := newTestEnv(t)
	e.account("alice", user.RoleUser)

	login := func(proto string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(`{"username":"alice","password":"`+testPassword+`"}`))
		req.RemoteAddr = "127.0.0.1:5000" // nginx on the same machine, a trusted proxy
		req.Header.Set("X-Forwarded-Proto", proto)
		rec := httptest.NewRecorder()
		e.handler.ServeHTTP(rec, req)
		return rec
	}
	rec := login("https")
	if !sessionCookie(t, rec).Secure {
		t.Error("cookie not Secure behind an HTTPS proxy")
	}
	if !strings.Contains(rec.Header().Get("Strict-Transport-Security"), "max-age=") {
		t.Error("no HSTS over HTTPS")
	}

	// Someone else can't claim HTTPS with the header
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	req.RemoteAddr = "203.0.113.9:5000"
	req.Header.Set("X-Forwarded-Proto", "https")
	rec = httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	if rec.Header().Get("Strict-Transport-Security") != "" {
		t.Error("HSTS for a forged X-Forwarded-Proto")
	}
}

func TestSecurityHeaders(t *testing.T) {
	e := newTestEnv(t)
	for _, path := range []string{"/login", "/api/me", "/health"} {
		rec := httptest.NewRecorder()
		e.handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		h := rec.Header()
		if h.Get("X-Content-Type-Options") != "nosniff" || h.Get("X-Frame-Options") != "DENY" || h.Get("Referrer-Policy") != "no-referrer" {
			t.Errorf("%s headers = %v", path, h)
		}
		csp := h.Get("Content-Security-Policy")
		if !strings.Contains(csp, "frame-ancestors 'none'") {
			t.Errorf("%s CSP = %q", path, csp)
		}
		if path == "/login" && !strings.Contains(csp, "connect-src 'self'") {
			t.Errorf("dashboard CSP = %q", csp)
		}
	}
}

// SMTP passwords never leave the server, even for admins, and an update
// that leaves the password empty keeps the saved one
func TestSMTPPasswordNotReturned(t *testing.T) {
	e := newTestEnv(t)
	admin, _ := e.account("admin", user.RoleAdmin)
	d := e.addDomain(admin, "example.com")

	cfg := map[string]any{"smtp_host": "smtp.relay.test", "smtp_port": 587, "smtp_user": "u", "smtp_pass": "relay-secret-pass"}
	e.expect(e.do(http.MethodPut, "/api/domains/"+d.ID, admin, map[string]any{"outbound_provider": "smtp", "outbound_config": cfg}), http.StatusOK, nil)

	body := e.do(http.MethodGet, "/api/domains", admin, nil).Body.String()
	if strings.Contains(body, "relay-secret-pass") || !strings.Contains(body, `"smtp_pass_set":true`) {
		t.Fatalf("domains = %s", body)
	}

	// Saving again without the password (as the dashboard does) keeps it
	cfg["smtp_pass"] = ""
	cfg["smtp_user"] = "u2"
	e.expect(e.do(http.MethodPut, "/api/domains/"+d.ID, admin, map[string]any{"outbound_provider": "smtp", "outbound_config": cfg}), http.StatusOK, nil)
	stored, err := e.domains.GetByID(t.Context(), d.ID)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		User string `json:"smtp_user"`
		Pass string `json:"smtp_pass"`
	}
	json.Unmarshal(stored.OutboundConfig, &got)
	if got.Pass != "relay-secret-pass" || got.User != "u2" {
		t.Fatalf("stored config = %+v", got)
	}
}
