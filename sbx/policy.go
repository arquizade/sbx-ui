package sbx

import (
	"context"
	"strings"
)

// AllowHosts adds allow rules for one or more hosts/CIDRs (globally or per sandbox).
func (c Client) AllowHosts(ctx context.Context, sandbox string, hosts []string) error {
	if len(hosts) == 0 {
		return nil
	}
	args := []string{"policy", "allow", "network"}
	if sandbox != "" {
		args = append(args, "--sandbox", sandbox)
	}
	args = append(args, strings.Join(hosts, ","))
	_, err := c.run(ctx, args...)
	return err
}

// DenyHost adds a deny rule for a host/IP/CIDR (globally or per sandbox).
func (c Client) DenyHost(ctx context.Context, sandbox, host string) error {
	args := []string{"policy", "deny", "network"}
	if sandbox != "" {
		args = append(args, "--sandbox", sandbox)
	}
	args = append(args, host)
	_, err := c.run(ctx, args...)
	return err
}

// ListPolicyRules returns active policy rules.
func (c Client) ListPolicyRules(ctx context.Context) (string, error) {
	return c.run(ctx, "policy", "ls", "--wide")
}

// PolicyLog returns policy activity including blocked/denied connection attempts.
func (c Client) PolicyLog(ctx context.Context) (string, error) {
	return c.run(ctx, "policy", "log")
}

// CheckNetwork checks whether a host:port destination is currently allowed or blocked.
func (c Client) CheckNetwork(ctx context.Context, target string) (string, error) {
	return c.run(ctx, "policy", "check", "network", target)
}

// CheckNetworkInSandbox evaluates a target in one sandbox's policy context.
func (c Client) CheckNetworkInSandbox(ctx context.Context, sandbox, target string) (string, error) {
	args := []string{"policy", "check", "network"}
	if sandbox != "" {
		args = append(args, "--sandbox", sandbox)
	}
	args = append(args, target)
	return c.run(ctx, args...)
}
