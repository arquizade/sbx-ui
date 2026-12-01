package sbx

import (
	"context"
	"fmt"
)

// ApprovalOption is one response offered by a pending approval.
type ApprovalOption struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// Approval is one entry of `sbx policy approval ls --json`.
type Approval struct {
	ID          string           `json:"id"`
	SandboxName string           `json:"sandbox_name"`
	Title       string           `json:"title"`
	Detail      string           `json:"detail"`
	CreatedAt   string           `json:"created_at"`
	Options     []ApprovalOption `json:"options"`
}

// Approvals lists pending approvals from the local daemon.
func (c Client) Approvals(ctx context.Context) ([]Approval, error) {
	out, err := c.run(ctx, "policy", "approval", "ls", "--json")
	if err != nil {
		return nil, err
	}
	var approvals []Approval
	if err := decodeJSON(out, &approvals); err != nil {
		return nil, fmt.Errorf("parse `sbx policy approval ls --json`: %w", err)
	}
	return approvals, nil
}

// InspectApproval returns the human-readable request and option IDs.
func (c Client) InspectApproval(ctx context.Context, id string) (string, error) {
	return c.run(ctx, "policy", "approval", "inspect", id)
}

// RespondApproval answers a pending approval with one of its offered options.
func (c Client) RespondApproval(ctx context.Context, id, option string) error {
	_, err := c.run(ctx, "policy", "approval", "respond", id, "--option", option)
	return err
}
