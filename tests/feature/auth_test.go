package feature_test

import (
	"net/http"
	"testing"

	"go.laravel.com/laraveltest"

	"sbx-ui/services"
	"sbx-ui/tests"
)

func TestTokenProtectsTheAPI(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"SBX_UI_TOKEN": "secret"}))
	services.From(client.Context()).Runner = fakeRunner{}

	client.GetJSON("/api/status").
		AssertStatus(http.StatusUnauthorized).
		AssertJSON(map[string]any{"kind": "unauthorized"})

	client.WithToken("wrong").GetJSON("/api/status").AssertStatus(http.StatusUnauthorized)
	client.WithToken("secret").GetJSON("/api/status").AssertOK()
}

func TestTokenQueryBootstrapsACookie(t *testing.T) {
	env := laraveltest.Env(map[string]string{"SBX_UI_TOKEN": "secret"})

	wrong := tests.New(t, env)
	wrong.WithoutRedirects().Get("/?token=wrong").AssertStatus(http.StatusUnauthorized)

	client := tests.New(t, env)
	client.WithoutRedirects().Get("/?token=secret").
		AssertStatus(http.StatusSeeOther).
		AssertCookie("sbx-ui-token", "secret")
}

func TestQueryTokenCookieAuthenticatesTheAPI(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"SBX_UI_TOKEN": "secret"}))
	services.From(client.Context()).Runner = fakeRunner{}

	// The login redirect stores the token cookie; dashboard fetches to /api
	// must accept that same cookie, which arrives encrypted.
	client = client.WithoutRedirects()
	client.Get("/?token=secret").AssertStatus(http.StatusSeeOther)
	client.GetJSON("/api/status").AssertOK()
}

func TestCrossSiteRequestsAreRejected(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"SBX_UI_TOKEN": "secret"}))

	client.WithHeader("Sec-Fetch-Site", "cross-site").
		WithToken("secret").
		GetJSON("/api/status").
		AssertForbidden().
		AssertJSON(map[string]any{"kind": "cross-origin"})
}
