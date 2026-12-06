// Package middleware holds the token gate that keeps the UI bound to the
// person who started it.
package middleware

import (
	"crypto/subtle"
	"net/http"
	"net/url"
	"strings"

	"go.laravel.com/web"

	"sbx-ui/handlers/api"
	"sbx-ui/services"
)

const cookieName = "sbx-ui-token"

// Token protects every route with the startup token and rejects cross-site
// browser requests. A token in the query is exchanged for an HttpOnly cookie,
// so same-origin fetches need no frontend auth code. An empty configured token
// lets every request through (tests and embedders).
type Token struct{}

func (Token) Handle(r *web.Request, next web.Next) *web.Response {
	token := services.From(r).Token
	if token == "" {
		return next(r)
	}

	if !sameOrigin(r) {
		return api.ErrorResponse(http.StatusForbidden, "cross-origin", "cross-origin request rejected")
	}
	if authorized(r, token) {
		return next(r)
	}

	if queryToken := r.URL.Query().Get("token"); queryToken != "" {
		if !tokenMatches(queryToken, token) {
			return api.ErrorResponse(http.StatusUnauthorized, "unauthorized", "invalid token")
		}
		return web.Redirect("/").
			WithStatus(http.StatusSeeOther).
			WithCookie(&http.Cookie{ // #nosec G124 -- loopback HTTP; Secure follows r.IsSecure(), plus HttpOnly and SameSite.
				Name:     cookieName,
				Value:    token,
				Path:     "/",
				HttpOnly: true,
				Secure:   r.IsSecure(),
				SameSite: http.SameSiteStrictMode,
			})
	}

	if strings.HasPrefix(r.URL.Path, "/api/") {
		return api.ErrorResponse(http.StatusUnauthorized, "unauthorized", "authentication required")
	}
	return web.Abort(http.StatusUnauthorized)
}

func authorized(r *web.Request, want string) bool {
	if value := r.CookieValue(cookieName); value != "" && tokenMatches(value, want) {
		return true
	}
	if bearer := r.BearerToken(); bearer != "" && tokenMatches(bearer, want) {
		return true
	}
	return false
}

func tokenMatches(got, want string) bool {
	if got == "" || want == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

func sameOrigin(r *web.Request) bool {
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
