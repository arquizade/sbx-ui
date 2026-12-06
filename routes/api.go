package routes

import (
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"sbx-ui/handlers/activity"
	"sbx-ui/handlers/api"
	"sbx-ui/handlers/approvals"
	"sbx-ui/handlers/policy"
	"sbx-ui/handlers/sandboxes"
	"sbx-ui/handlers/settings"
	"sbx-ui/handlers/status"
)

// API registers the JSON endpoints the dashboard calls. Laravel prefixes every
// path here with /api.
func API(route *routing.Router, cfg *config.Config) {
	route.Get("/status", status.Show)
	route.Get("/sandboxes", sandboxes.Index)
	route.Post("/sandboxes", sandboxes.Store)
	route.Post("/sandboxes/{name}/start", sandboxes.Start)
	route.Post("/sandboxes/{name}/stop", sandboxes.Stop)
	route.Post("/sandboxes/{name}/exec", sandboxes.Exec)
	route.Post("/sandboxes/{name}/run", sandboxes.Run)
	route.Post("/sandboxes/{name}/remove", sandboxes.Destroy)

	route.Get("/policy", policy.Index)
	route.Post("/policy/allow", policy.Allow)
	route.Post("/policy/deny", policy.Deny)
	route.Get("/policy/check", policy.Check)

	route.Get("/approvals", approvals.Index)
	route.Get("/approvals/{id}", approvals.Show)
	route.Post("/approvals/{id}/respond", approvals.Respond)

	route.Get("/activity", activity.Index)

	route.Get("/settings", settings.Show)
	route.Put("/settings", settings.Update)

	route.Fallback(func(r *web.Request) *web.Response {
		return api.ErrorResponse(404, "not-found", "unknown API endpoint: "+r.URL.Path)
	})
}
