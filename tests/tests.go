// Package tests builds the application for feature tests.
package tests

import (
	"testing"

	"go.laravel.com/laraveltest"

	"sbx-ui/bootstrap"
)

// New builds an isolated application. The app has no database, so there is no
// RefreshDatabase: settings live in a temporary directory and sbx itself is
// replaced per test through services.From(client.Context()).
func New(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	with = append([]laraveltest.Option{
		laraveltest.Env(map[string]string{
			"APP_ENV":           "testing",
			"APP_DEBUG":         "true",
			"CACHE_STORE":       "memory",
			"FEATURE_STORE":     "memory",
			"INERTIA_SSR":       "false",
			"LOG_CHANNEL":       "stderr",
			"OTEL_SDK_DISABLED": "true",
			"QUEUE_CONNECTION":  "sync",
			"SBX_UI_CONFIG_DIR": t.TempDir(),
			"SBX_UI_TOKEN":      "",
			"SESSION_DRIVER":    "memory",
			"WORKFLOW_STORE":    "memory",
		}),
	}, with...)

	return laraveltest.New(t, bootstrap.Options(), with...)
}
