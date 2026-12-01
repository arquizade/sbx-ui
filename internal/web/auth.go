package web

import (
	"crypto/subtle"
	"net/http"
	"net/url"
	"strings"
)

const authCookie = "sbx-ui-token"

// withAuth protects the whole handler with a token and rejects cross-site
// browser requests. A token in the query is exchanged for an HttpOnly cookie,
// so normal same-origin fetches need no frontend auth code.
func (s *Server) withAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !sameOrigin(r) {
			writeError(w, http.StatusForbidden, "cross-origin", "cross-origin request rejected")
			return
		}
		if s.authorized(r) {
			next.ServeHTTP(w, r)
			return
		}
		if s.bootstrapToken(w, r) {
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
			return
		}
		http.Error(w, "authentication required: open the URL printed by sbx-ui (with ?token=...)", http.StatusUnauthorized)
	})
}

func (s *Server) authorized(r *http.Request) bool {
	if c, err := r.Cookie(authCookie); err == nil && tokenMatches(c.Value, s.AuthToken) {
		return true
	}
	auth := r.Header.Get("Authorization")
	if strings.HasPrefix(auth, "Bearer ") && tokenMatches(strings.TrimPrefix(auth, "Bearer "), s.AuthToken) {
		return true
	}
	return false
}

func (s *Server) bootstrapToken(w http.ResponseWriter, r *http.Request) bool {
	token := r.URL.Query().Get("token")
	if token == "" {
		return false
	}
	if !tokenMatches(token, s.AuthToken) {
		writeError(w, http.StatusUnauthorized, "unauthorized", "invalid token")
		return true
	}
	http.SetCookie(w, &http.Cookie{ // #nosec G124 -- loopback serves HTTP; Secure is set from r.TLS when TLS is present.
		Name:     authCookie,
		Value:    s.AuthToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   r.TLS != nil,
		SameSite: http.SameSiteStrictMode,
	})
	// Redirect to a fixed path rather than echoing the tokenized URL. The
	// cookie is now set, so the UI reloads normally without the query string.
	http.Redirect(w, r, "/", http.StatusSeeOther)
	return true
}

func tokenMatches(got, want string) bool {
	if got == "" || want == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

func sameOrigin(r *http.Request) bool {
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		return false
	}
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
