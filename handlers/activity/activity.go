// Package activity serves the policy connection log.
package activity

import (
	"context"

	"go.laravel.com/web"

	"sbx-ui/handlers/api"
	"sbx-ui/sbx"
)

type payload struct {
	Allowed   []map[string]any `json:"allowed"`
	Blocked   []map[string]any `json:"blocked"`
	FetchedAt string           `json:"fetchedAt"`
}

// Index returns allowed and blocked connection attempts. Entries stay maps
// because the CLI's per-entry shape varies with the kind of attempt.
func Index(r *web.Request) *web.Response {
	return api.Do(r, func(ctx context.Context, c sbx.Client) (any, error) {
		act, err := c.Activity(ctx)
		if err != nil {
			return nil, err
		}
		if act.Allowed == nil {
			act.Allowed = []map[string]any{}
		}
		if act.Blocked == nil {
			act.Blocked = []map[string]any{}
		}
		return payload{Allowed: act.Allowed, Blocked: act.Blocked, FetchedAt: api.Now()}, nil
	})
}
