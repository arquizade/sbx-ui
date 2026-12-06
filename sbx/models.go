package sbx

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// Sandbox is one row of `sbx ls --format json`.
type Sandbox struct {
	Name       string   `json:"name"`
	ID         string   `json:"id"`
	Agent      string   `json:"agent"`
	Status     string   `json:"status"`
	LastUsedAt string   `json:"last_used_at"`
	Mounts     []string `json:"mounts"`
	Workspaces []string `json:"workspaces"`
	CreatedAt  string   `json:"created_at"`
}

// Provenance records how a policy rule came into existence.
type Provenance struct {
	CreatedVia string `json:"created_via"`
}

// PolicyRule is one entry of `sbx policy ls --json`. ID is the handle
// `sbx policy rm --id` expects, so rules can be removed without table scraping.
type PolicyRule struct {
	ID           string      `json:"id"`
	Name         string      `json:"name"`
	PolicyID     string      `json:"policy_id"`
	Scope        string      `json:"scope"`
	AppliesTo    string      `json:"applies_to"`
	ResourceType string      `json:"resource_type"`
	Decision     string      `json:"decision"`
	Resources    []string    `json:"resources"`
	Origin       string      `json:"origin"`
	Layer        string      `json:"layer"`
	Status       string      `json:"status"`
	Editable     bool        `json:"editable"`
	Provenance   *Provenance `json:"provenance"`
	Actions      []string    `json:"actions"`
}

// PolicyActivity is `sbx policy log --json`: connection attempts sbx allowed or
// blocked. Entries are left as maps because the CLI's per-entry shape is not
// documented and changes with the kind of attempt.
type PolicyActivity struct {
	Allowed []map[string]any `json:"allowed"`
	Blocked []map[string]any `json:"blocked"`
}

// Sandboxes lists sandboxes with their metadata as structured JSON.
func (c Client) Sandboxes(ctx context.Context) ([]Sandbox, error) {
	out, err := c.run(ctx, "ls", "--format", "json")
	if err != nil {
		return nil, err
	}
	var list []Sandbox
	if err := decodeJSON(out, &list); err != nil {
		return nil, fmt.Errorf("parse `sbx ls --format json`: %w", err)
	}
	return list, nil
}

// PolicyRules lists policy rules with ids and provenance.
func (c Client) PolicyRules(ctx context.Context) ([]PolicyRule, error) {
	out, err := c.run(ctx, "policy", "ls", "--json")
	if err != nil {
		return nil, err
	}
	var wrapper struct {
		Rules []PolicyRule `json:"rules"`
	}
	if err := decodeJSON(out, &wrapper); err != nil {
		return nil, fmt.Errorf("parse `sbx policy ls --json`: %w", err)
	}
	return wrapper.Rules, nil
}

// Activity returns allowed and blocked connection attempts.
func (c Client) Activity(ctx context.Context) (PolicyActivity, error) {
	out, err := c.run(ctx, "policy", "log", "--json")
	if err != nil {
		return PolicyActivity{}, err
	}
	var act PolicyActivity
	if err := decodeJSON(out, &act); err != nil {
		return PolicyActivity{}, fmt.Errorf("parse `sbx policy log --json`: %w", err)
	}
	return act, nil
}

// Version returns the sbx version banner, used to surface CLI drift in the UI.
func (c Client) Version(ctx context.Context) (string, error) {
	return c.run(ctx, "--version")
}

// decodeJSON tolerates empty output: several sbx commands print nothing rather
// than an empty document when there is nothing to report.
func decodeJSON(raw string, target any) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	return json.Unmarshal([]byte(raw), target)
}
