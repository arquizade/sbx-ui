package routes

import (
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"sbx-ui/handlers/dashboard"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Get("/", dashboard.Show).Name("dashboard")

	// The dashboard switches tabs on the client, so any other path boots the
	// same page instead of 404ing on a reload.
	route.Fallback(func(*web.Request) *web.Response {
		return inertia.Render("Dashboard")
	})
}
