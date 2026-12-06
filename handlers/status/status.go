// Package status reports the resolved sbx CLI version.
package status

import (
	"go.laravel.com/web"

	"sbx-ui/handlers/api"
)

type response struct {
	OK           bool   `json:"ok"`
	UIVersion    string `json:"uiVersion"`
	Version      string `json:"version,omitempty"`
	Binary       string `json:"binary"`
	Cloud        bool   `json:"cloud"`
	SettingsPath string `json:"settingsPath"`
	Error        string `json:"error,omitempty"`
	Kind         string `json:"kind,omitempty"`
	CheckedAt    string `json:"checkedAt"`
}

// Show reports the CLI version. A missing binary is reported as data rather
// than an error so the UI can render a banner instead of a blank page.
func Show(r *web.Request) *web.Response {
	store, fail := api.Store(r)
	if fail != nil {
		return fail
	}
	st, err := store.Load()
	if err != nil {
		return api.ErrorResponse(500, "settings", err.Error())
	}

	resp := response{
		UIVersion:    api.Version,
		Binary:       st.Binary,
		Cloud:        st.Cloud,
		SettingsPath: store.Path(),
		CheckedAt:    api.Now(),
	}

	ctx, cancel := api.Timeout(r, st)
	defer cancel()

	version, err := api.Client(r, st).Version(ctx)
	if err != nil {
		resp.Kind = api.KindOf(err)
		resp.Error = err.Error()
		return web.JSON(resp)
	}
	resp.OK = true
	resp.Version = version
	return web.JSON(resp)
}
