package sbx

import "strings"

// TerminalCommand returns the shell command a terminal window should run to
// attach to an existing sandbox. The name is single-quoted even though the HTTP
// handler validates it first: this string is handed to a shell, and quoting here
// keeps it safe if the helper is reused somewhere without that check.
func TerminalCommand(binary string, cloud bool, name string) string {
	if binary == "" {
		binary = "sbx"
	}
	parts := []string{shellQuote(binary)}
	if cloud {
		parts = append(parts, "--cloud")
	}
	parts = append(parts, "exec", "-it", shellQuote(name), "bash")
	return strings.Join(parts, " ")
}

// TerminalRunCommand returns the shell command a terminal window should run to
// attach the agent in an existing sandbox interactively.
func TerminalRunCommand(binary string, cloud bool, name string) string {
	if binary == "" {
		binary = "sbx"
	}
	parts := []string{shellQuote(binary)}
	if cloud {
		parts = append(parts, "--cloud")
	}
	parts = append(parts, "run", "--name", shellQuote(name))
	return strings.Join(parts, " ")
}

// shellQuote wraps a value in single quotes, escaping embedded single quotes the
// way POSIX shells expect.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
