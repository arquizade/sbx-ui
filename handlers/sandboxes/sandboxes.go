// Package sandboxes handles the sandbox list, creation, and lifecycle.
package sandboxes

import (
	"context"
	"errors"

	"go.laravel.com/web"

	"sbx-ui/handlers/api"
	"sbx-ui/sbx"
	"sbx-ui/services"
	"sbx-ui/terminal"
)

type listPayload struct {
	Sandboxes []sbx.Sandbox `json:"sandboxes"`
	Count     int           `json:"count"`
	FetchedAt string        `json:"fetchedAt"`
}

type actionPayload struct {
	OK     bool   `json:"ok"`
	Name   string `json:"name"`
	Action string `json:"action"`
}

type createRequest struct {
	Agent     string `json:"agent"`
	Workspace string `json:"workspace"`
	Name      string `json:"name"`
}

type startEvent struct {
	Action string `json:"action"`
	Agent  string `json:"agent"`
	Name   string `json:"name"`
}

type outputEvent struct {
	Stream string `json:"stream"`
	Data   string `json:"data"`
}

type doneEvent struct {
	OK     bool   `json:"ok"`
	Action string `json:"action"`
	Name   string `json:"name"`
}

// Index lists sandboxes as structured JSON.
func Index(r *web.Request) *web.Response {
	return api.Do(r, func(ctx context.Context, c sbx.Client) (any, error) {
		list, err := c.Sandboxes(ctx)
		if err != nil {
			return nil, err
		}
		if list == nil {
			list = []sbx.Sandbox{}
		}
		return listPayload{Sandboxes: list, Count: len(list), FetchedAt: api.Now()}, nil
	})
}

// Store runs `sbx create` and streams its progress as server-sent events.
func Store(r *web.Request) *web.Response {
	var req createRequest
	if err := r.BindInto(&req); err != nil {
		return api.ErrorResponse(400, "invalid-body", err.Error())
	}
	if !api.ValidAgent(req.Agent) {
		return api.ErrorResponse(400, "invalid-agent", "invalid agent")
	}
	if req.Name != "" && !api.ValidSandboxName(req.Name) {
		return api.InvalidName(req.Name)
	}
	if !api.ValidWorkspace(req.Workspace) {
		return api.ErrorResponse(400, "invalid-workspace", "workspace must be an absolute path")
	}

	st, fail := api.LoadSettings(r)
	if fail != nil {
		return fail
	}
	client := api.Client(r, st)

	return web.StreamEvents(func(send func(web.Event) error) error {
		ctx, cancel := api.Timeout(r, st)
		defer cancel()

		if err := send(web.Event{Name: "start", Data: startEvent{Action: "create", Agent: req.Agent, Name: req.Name}}); err != nil {
			return err
		}

		err := client.CreateSandbox(ctx, sbx.CreateSandboxRequest{
			Agent: req.Agent, Workspace: req.Workspace, Name: req.Name,
		}, func(ev sbx.StreamEvent) error {
			return send(web.Event{Name: "output", Data: outputEvent{Stream: ev.Stream, Data: ev.Data}})
		})
		if err != nil {
			// Report the failure as the final event rather than aborting the
			// stream, so the client can show it alongside the output.
			_ = send(web.Event{Name: "error", Data: api.ErrorBody{Error: err.Error(), Kind: api.KindOf(err)}})
			return nil
		}

		return send(web.Event{Name: "done", Data: doneEvent{OK: true, Action: "create", Name: req.Name}})
	}).
		WithHeader("Cache-Control", "no-cache").
		WithHeader("Connection", "keep-alive").
		WithHeader("X-Accel-Buffering", "no")
}

// Start restarts a stopped sandbox without attaching.
func Start(r *web.Request) *web.Response {
	return action(r, "start", func(ctx context.Context, c sbx.Client, name string) error {
		return c.StartSandbox(ctx, name)
	})
}

// Stop stops one sandbox without removing it.
func Stop(r *web.Request) *web.Response {
	return action(r, "stop", func(ctx context.Context, c sbx.Client, name string) error {
		return c.StopSandbox(ctx, name)
	})
}

// Destroy deletes one sandbox and its state.
func Destroy(r *web.Request) *web.Response {
	return action(r, "remove", func(ctx context.Context, c sbx.Client, name string) error {
		return c.RemoveSandbox(ctx, name)
	})
}

func action(r *web.Request, action string, fn func(context.Context, sbx.Client, string) error) *web.Response {
	name := r.PathValue("name")
	if !api.ValidSandboxName(name) {
		return api.InvalidName(name)
	}
	return api.Do(r, func(ctx context.Context, c sbx.Client) (any, error) {
		if err := fn(ctx, c, name); err != nil {
			return nil, err
		}
		return actionPayload{OK: true, Name: name, Action: action}, nil
	})
}

// Exec attaches an interactive shell in the host's terminal.
func Exec(r *web.Request) *web.Response {
	return openTerminal(r, "exec", sbx.TerminalCommand)
}

// Run attaches the sandbox's agent interactively.
func Run(r *web.Request) *web.Response {
	return openTerminal(r, "run", sbx.TerminalRunCommand)
}

func openTerminal(r *web.Request, action string, command func(string, bool, string) string) *web.Response {
	name := r.PathValue("name")
	if !api.ValidSandboxName(name) {
		return api.InvalidName(name)
	}

	st, fail := api.LoadSettings(r)
	if fail != nil {
		return fail
	}

	open := services.From(r).Terminal
	if open == nil {
		open = terminal.Open
	}

	ctx, cancel := api.Timeout(r, st)
	defer cancel()

	if err := open(ctx, command(st.Binary, st.Cloud, name)); err != nil {
		if errors.Is(err, terminal.ErrUnsupported) {
			return api.ErrorResponse(501, "terminal-unsupported", err.Error())
		}
		return api.ErrorResponse(502, "terminal-failed", err.Error())
	}
	return web.JSON(actionPayload{OK: true, Name: name, Action: action})
}
