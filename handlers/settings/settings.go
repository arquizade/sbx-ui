// Package settings reads and writes the user's CLI preferences.
package settings

import (
	"go.laravel.com/web"

	"sbx-ui/handlers/api"
	settingsstore "sbx-ui/settings"
)

type payload struct {
	Settings  settingsstore.Settings `json:"settings"`
	Path      string                 `json:"path"`
	UIVersion string                 `json:"uiVersion"`
}

// Show returns the persisted settings and where they live.
func Show(r *web.Request) *web.Response {
	store, fail := api.Store(r)
	if fail != nil {
		return fail
	}
	st, err := store.Load()
	if err != nil {
		return api.ErrorResponse(500, "settings", err.Error())
	}
	return web.JSON(payload{Settings: st, Path: store.Path(), UIVersion: api.Version})
}

// Update validates and atomically persists new settings.
func Update(r *web.Request) *web.Response {
	store, fail := api.Store(r)
	if fail != nil {
		return fail
	}

	var incoming settingsstore.Settings
	if err := r.BindInto(&incoming); err != nil {
		return api.ErrorResponse(400, "invalid-body", err.Error())
	}
	normalized, err := incoming.Validate()
	if err != nil {
		return api.ErrorResponse(400, "invalid-settings", err.Error())
	}
	if err := store.Save(normalized); err != nil {
		return api.ErrorResponse(500, "settings", err.Error())
	}
	return web.JSON(payload{Settings: normalized, Path: store.Path(), UIVersion: api.Version})
}
