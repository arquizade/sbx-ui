package dashboard

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

// Show renders the single dashboard page. The views fetch their data from the
// JSON API on mount, so the page itself needs no props.
func Show(r *web.Request) *web.Response {
	return inertia.Render("Dashboard")
}
