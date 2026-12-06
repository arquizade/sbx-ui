// Package approvals handles pending policy approvals.
package approvals

import (
	"context"

	"go.laravel.com/web"

	"sbx-ui/handlers/api"
	"sbx-ui/sbx"
)

type listPayload struct {
	Approvals []sbx.Approval `json:"approvals"`
	FetchedAt string         `json:"fetchedAt"`
}

type inspectPayload struct {
	Approval   sbx.Approval `json:"approval"`
	Inspection string       `json:"inspection"`
	FetchedAt  string       `json:"fetchedAt"`
}

type respondRequest struct {
	Option string `json:"option"`
}

type respondPayload struct {
	OK     bool   `json:"ok"`
	ID     string `json:"id"`
	Option string `json:"option"`
}

// Index lists pending approvals from the local daemon.
func Index(r *web.Request) *web.Response {
	return api.Do(r, func(ctx context.Context, c sbx.Client) (any, error) {
		list, err := c.Approvals(ctx)
		if err != nil {
			return nil, err
		}
		if list == nil {
			list = []sbx.Approval{}
		}
		return listPayload{Approvals: list, FetchedAt: api.Now()}, nil
	})
}

// Show returns the human-readable inspection for one approval.
func Show(r *web.Request) *web.Response {
	id := r.PathValue("id")
	if !api.ValidApprovalID(id) {
		return api.ErrorResponse(400, "invalid-id", "invalid approval id")
	}
	return api.Do(r, func(ctx context.Context, c sbx.Client) (any, error) {
		inspection, err := c.InspectApproval(ctx, id)
		if err != nil {
			return nil, err
		}
		return inspectPayload{
			Approval:   sbx.Approval{ID: id},
			Inspection: inspection,
			FetchedAt:  api.Now(),
		}, nil
	})
}

// Respond answers a pending approval with one of its offered options.
func Respond(r *web.Request) *web.Response {
	id := r.PathValue("id")
	if !api.ValidApprovalID(id) {
		return api.ErrorResponse(400, "invalid-id", "invalid approval id")
	}

	var req respondRequest
	if err := r.BindInto(&req); err != nil {
		return api.ErrorResponse(400, "invalid-body", err.Error())
	}
	if !api.ValidApprovalID(req.Option) {
		return api.ErrorResponse(400, "invalid-option", "invalid approval option")
	}

	return api.Do(r, func(ctx context.Context, c sbx.Client) (any, error) {
		if err := c.RespondApproval(ctx, id, req.Option); err != nil {
			return nil, err
		}
		return respondPayload{OK: true, ID: id, Option: req.Option}, nil
	})
}
