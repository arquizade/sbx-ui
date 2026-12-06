// Package services holds the objects built once per application and shared by
// every request: the settings store, the sbx runner, and the terminal opener.
package services

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"sbx-ui/sbx"
	"sbx-ui/settings"
	"sbx-ui/terminal"
)

// Services is the application's shared state.
type Services struct {
	Settings *settings.Store
	// Err records a startup failure so handlers can answer 500 instead of
	// panicking. It is nil on a healthy start.
	Err error
	// Runner executes sbx commands. Tests replace it with a fake.
	Runner sbx.Runner
	// Terminal opens an attach command in the user's terminal.
	Terminal func(context.Context, string) error
	// Token is the API token. Empty disables the auth gate (tests, embedders).
	Token string
}

// New opens the settings store under the user's config directory. It returns a
// value because laravel.BuildServices stores a pointer to it, which is what
// services.From retrieves.
func New(env *config.Env, _ *laravel.App) Services {
	svc := Services{Terminal: terminal.Open, Token: env.String("SBX_UI_TOKEN", "")}

	dir := env.String("SBX_UI_CONFIG_DIR", "")
	if dir == "" {
		configDir, err := os.UserConfigDir()
		if err != nil {
			svc.Err = fmt.Errorf("locate config directory: %w", err)
			return svc
		}
		dir = filepath.Join(configDir, "sbx-ui")
	}

	store, err := settings.Open(dir)
	if err != nil {
		svc.Err = fmt.Errorf("open settings: %w", err)
		return svc
	}
	svc.Settings = store
	return svc
}

// From returns the application's services.
func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
