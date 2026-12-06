package bootstrap

import (
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	laravelmw "go.laravel.com/middleware"
	"go.laravel.com/web"

	"sbx-ui/handlers/api"
	"sbx-ui/middleware"
	"sbx-ui/resources"
	"sbx-ui/routes"
	"sbx-ui/services"
)

// Options describes the whole application. There is no database: settings live
// in the user's config directory and sbx state lives in the CLI.
func Options() laravel.Options {
	return laravel.Options{
		Routes: laravel.Routes{
			Web:    routes.Web,
			API:    routes.API,
			Health: "/up",
		},
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			m.Web.Append(middleware.Token{})
			// API routes start with an empty stack, so decrypt the token cookie
			// there too; otherwise the gate compares the encrypted value.
			m.API.Append(laravelmw.EncryptCookies{})
			m.API.Append(middleware.Token{})

			m.Web.Append(inertia.Middleware{
				RootID:    "root",
				ErrorPage: "Error",
				Share:     share,
			})
		},
		Views:    resources.Views,
		Services: laravel.BuildServices(services.New),
	}
}

func share(r *web.Request) (inertia.Props, error) {
	return inertia.Props{
		"appName":   config.From(r).App.Name,
		"uiVersion": api.Version,
	}, nil
}
