package auth

import (
	"net/http"
	"time"

	"github.com/hdmavani/mailvault/internal/security"
)

// SessionCookie holds the dashboard's login session. It is HttpOnly, so no
// script in the page can read it (an injected one couldn't steal the
// session), and SameSite=Strict, so other sites can't send it. API clients
// keep using the bearer header.
const SessionCookie = "auth_token"

// SessionHeader must accompany every change made with the session cookie.
// Other sites can't add a custom header to a request without CORS, which
// maild doesn't allow, so this blocks cross-site request forgery even where
// SameSite isn't enforced.
const SessionHeader = "X-Requested-With"

// sessionLifetime matches the login token's lifetime
const sessionLifetime = 24 * time.Hour

// SetSessionCookie stores a login token in the session cookie. It is Secure
// whenever the browser connected over HTTPS.
func SetSessionCookie(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookie,
		Value:    token,
		Path:     "/",
		MaxAge:   int(sessionLifetime.Seconds()),
		HttpOnly: true,
		Secure:   security.IsHTTPS(r),
		SameSite: http.SameSiteStrictMode,
	})
}

// ClearSessionCookie ends the browser's session
func ClearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookie,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   security.IsHTTPS(r),
		SameSite: http.SameSiteStrictMode,
	})
}

// safeMethod reports whether a request only reads
func safeMethod(m string) bool {
	return m == http.MethodGet || m == http.MethodHead || m == http.MethodOptions
}

// HandleLogout clears the session cookie. The token itself stays valid until
// it expires; changing the password ends every session at once.
func (h *Handler) HandleLogout(w http.ResponseWriter, r *http.Request) {
	ClearSessionCookie(w, r)
	w.WriteHeader(http.StatusNoContent)
}
