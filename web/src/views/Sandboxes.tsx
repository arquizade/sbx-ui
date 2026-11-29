import { useState, type ReactNode } from "react";
import { Box, Info, Play, Square, Terminal, Trash2, X } from "lucide-react";
import { api, when } from "../api";
import type { Sandbox } from "../api";
import { useAsync } from "../hooks";
import { Badge, Button, ConfirmDialog, Empty, ErrorBox, Filter, Loading, Panel } from "../ui";
import type { Tone } from "../ui";

type LifecycleAction = { kind: "start" | "stop" | "remove"; name: string };

const RUNNING = new Set(["running", "started", "active"]);

function isRunning(status: string): boolean {
  return RUNNING.has(status.toLowerCase());
}

function statusTone(status: string): Tone {
  switch (status.toLowerCase()) {
    case "running":
    case "started":
    case "active":
      return "ok";
    case "error":
    case "failed":
      return "deny";
    case "stopped":
    case "paused":
      return "muted";
    default:
      return "info";
  }
}

function actionCopy(action: LifecycleAction) {
  switch (action.kind) {
    case "start":
      return {
        title: `Start ${action.name}?`,
        description:
          "Runs this sandbox's agent again with sbx run --detach. Workspaces and mounts stay as they are.",
        confirmLabel: "Start",
        busyLabel: "Starting…",
        destructive: false,
      };
    case "stop":
      return {
        title: `Stop ${action.name}?`,
        description: "Stops the sandbox without removing it. Its state and files are preserved.",
        confirmLabel: "Stop",
        busyLabel: "Stopping…",
        destructive: true,
      };
    case "remove":
      return {
        title: `Remove ${action.name}?`,
        description:
          "Deletes the sandbox, its containers and its state. This cannot be undone; host files stay untouched.",
        confirmLabel: "Remove",
        busyLabel: "Removing…",
        destructive: true,
      };
  }
}

function Detail({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="contents">
      <dt className="text-[10px] font-semibold tracking-wide text-muted uppercase">{label}</dt>
      <dd className="min-w-0 text-xs text-slate-300">{children}</dd>
    </div>
  );
}

function PathList({ paths }: { paths?: string[] }) {
  if (!paths?.length) return <span className="text-muted">—</span>;
  return (
    <ul className="space-y-1">
      {paths.map((p) => (
        <li key={p} className="font-mono text-[11px] break-all">
          {p}
        </li>
      ))}
    </ul>
  );
}

/** Full-row detail used by the right-hand drawer; fixed so it spans the window. */
function SandboxInfo({ sandbox, onClose }: { sandbox: Sandbox; onClose: () => void }) {
  return (
    <>
      <div
        data-testid="drawer-backdrop"
        aria-hidden="true"
        onClick={onClose}
        className="fixed inset-0 z-40 bg-black/50"
      />
      <aside
        role="dialog"
        aria-modal="true"
        aria-label={`${sandbox.name} details`}
        className="drawer-in fixed inset-y-0 right-0 z-50 flex w-full max-w-md flex-col border-l border-edge bg-surface shadow-2xl"
      >
        <header className="flex items-start justify-between gap-3 border-b border-edge px-4 py-3">
          <div className="min-w-0">
            <h2 className="truncate font-mono text-sm font-semibold text-ink">{sandbox.name}</h2>
            <p className="mt-0.5 text-xs text-muted">Sandbox details</p>
          </div>
          <Button ariaLabel="Close details" onClick={onClose}>
            <X size={12} aria-hidden />
            Close
          </Button>
        </header>

        <div className="flex-1 overflow-y-auto px-4 py-4">
          <div className="flex items-center gap-2">
            <Badge tone={statusTone(sandbox.status)}>{sandbox.status || "unknown"}</Badge>
            <span className="font-mono text-xs text-muted">{sandbox.agent || "—"}</span>
          </div>
          <dl className="mt-4 grid grid-cols-[6.5rem_1fr] gap-x-3 gap-y-3">
            <Detail label="ID">
              <span className="font-mono break-all">{sandbox.id || "—"}</span>
            </Detail>
            <Detail label="Created">{when(sandbox.created_at)}</Detail>
            <Detail label="Last used">{when(sandbox.last_used_at)}</Detail>
            <Detail label="Workspaces">
              <PathList paths={sandbox.workspaces} />
            </Detail>
            <Detail label="Mounts">
              <PathList paths={sandbox.mounts} />
            </Detail>
          </dl>
        </div>
      </aside>
    </>
  );
}

export default function Sandboxes() {
  const { data, error, loading, reload } = useAsync(() => api.sandboxes());
  const [query, setQuery] = useState("");
  const [action, setAction] = useState<LifecycleAction | null>(null);
  const [busy, setBusy] = useState(false);
  const [actionError, setActionError] = useState<string | null>(null);
  const [execBusy, setExecBusy] = useState<string | null>(null);
  const [execError, setExecError] = useState<string | null>(null);
  const [info, setInfo] = useState<Sandbox | null>(null);

  const sandboxes = data?.sandboxes ?? [];
  const needle = query.trim().toLowerCase();
  const visible = needle
    ? sandboxes.filter((s) =>
        [s.name, s.agent, s.status, ...s.workspaces].join(" ").toLowerCase().includes(needle),
      )
    : sandboxes;

  const running = sandboxes.filter((s) => s.status.toLowerCase() === "running").length;

  const ask = (kind: LifecycleAction["kind"], name: string) => {
    setActionError(null);
    setAction({ kind, name });
  };

  const cancel = () => {
    setAction(null);
    setActionError(null);
  };

  const runAction = async (current: LifecycleAction) => {
    setBusy(true);
    setActionError(null);
    try {
      if (current.kind === "start") {
        await api.startSandbox(current.name);
      } else if (current.kind === "stop") {
        await api.stopSandbox(current.name);
      } else {
        await api.removeSandbox(current.name);
      }
      setAction(null);
      setInfo(null);
      reload();
    } catch (err) {
      setActionError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  const openTerminal = async (name: string) => {
    setExecError(null);
    setExecBusy(name);
    try {
      await api.execSandbox(name);
    } catch (err) {
      setExecError(err instanceof Error ? err.message : String(err));
    } finally {
      setExecBusy(null);
    }
  };

  return (
    <Panel
      icon={Box}
      bleed
      title="Sandboxes"
      subtitle={
        data
          ? `${data.count} total · ${running} running · fetched ${when(data.fetchedAt)}`
          : "Reading `sbx ls --format json`"
      }
      actions={<Filter value={query} onChange={setQuery} placeholder="Filter sandboxes…" />}
    >
      {loading && !data ? <Loading /> : null}
      {error ? <ErrorBox message={error} onRetry={reload} /> : null}
      {execError ? <ErrorBox title="Terminal failed" message={execError} /> : null}

      {data && visible.length === 0 ? (
        <Empty>
          {sandboxes.length === 0
            ? "No sandboxes yet. Create one with `sbx create`."
            : "No sandbox matches this filter."}
        </Empty>
      ) : null}

      {visible.length > 0 ? (
        <div className="w-full overflow-x-auto">
          <table className="grid">
            <thead>
              <tr>
                <th>Name</th>
                <th>Status</th>
                <th>Agent</th>
                <th>Workspaces</th>
                <th>Mounts</th>
                <th>Last used</th>
                <th>Created</th>
                <th>Actions</th>
              </tr>
            </thead>
            <tbody>
              {visible.map((s) => (
                <tr key={s.id || s.name} onClick={() => setInfo(s)} className="cursor-pointer">
                  <td className="font-mono text-ink">
                    <span className="inline-flex items-center gap-1.5">
                      {s.name}
                      <button
                        type="button"
                        aria-label={`Info about ${s.name}`}
                        onClick={(event) => {
                          event.stopPropagation();
                          setInfo(s);
                        }}
                        className="text-muted transition-colors hover:text-ink"
                      >
                        <Info size={12} aria-hidden />
                      </button>
                    </span>
                  </td>
                  <td>
                    <Badge tone={statusTone(s.status)}>{s.status || "unknown"}</Badge>
                  </td>
                  <td className="font-mono text-muted">{s.agent || "—"}</td>
                  <td className="font-mono text-muted">
                    {s.workspaces?.length ? (
                      <span title={s.workspaces.join("\n")}>
                        {s.workspaces.map((w) => w.split("/").pop()).join(", ")}
                      </span>
                    ) : (
                      "—"
                    )}
                  </td>
                  <td className="text-muted">{s.mounts?.length ?? 0}</td>
                  <td className="whitespace-nowrap text-muted">{when(s.last_used_at)}</td>
                  <td className="whitespace-nowrap text-muted">{when(s.created_at)}</td>
                  <td onClick={(event) => event.stopPropagation()}>
                    <div className="flex flex-wrap items-center gap-1">
                      {isRunning(s.status) ? (
                        <Button
                          ariaLabel={`Stop ${s.name}`}
                          variant="destructive"
                          className="px-2 py-1 text-[11px]"
                          onClick={() => ask("stop", s.name)}
                        >
                          <Square size={11} aria-hidden />
                          Stop
                        </Button>
                      ) : (
                        <Button
                          ariaLabel={`Start ${s.name}`}
                          variant="primary"
                          className="px-2 py-1 text-[11px]"
                          onClick={() => ask("start", s.name)}
                        >
                          <Play size={11} aria-hidden />
                          Start
                        </Button>
                      )}
                      <Button
                        ariaLabel={`Exec ${s.name}`}
                        disabled={execBusy === s.name}
                        className="px-2 py-1 text-[11px]"
                        onClick={() => openTerminal(s.name)}
                      >
                        <Terminal size={11} aria-hidden />
                        {execBusy === s.name ? "Opening…" : "Exec"}
                      </Button>
                      <Button
                        ariaLabel={`Remove ${s.name}`}
                        className="px-2 py-1 text-[11px]"
                        onClick={() => ask("remove", s.name)}
                      >
                        <Trash2 size={11} aria-hidden />
                        Remove
                      </Button>
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : null}

      {info ? <SandboxInfo sandbox={info} onClose={() => setInfo(null)} /> : null}

      {action ? (
        <ConfirmDialog
          {...actionCopy(action)}
          busy={busy}
          error={actionError}
          onCancel={cancel}
          onConfirm={() => runAction(action)}
        />
      ) : null}
    </Panel>
  );
}
