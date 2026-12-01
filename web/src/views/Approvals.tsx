import { useState } from "react";
import { Check, Eye, Inbox, X } from "lucide-react";
import { api, when } from "../api";
import type { Approval } from "../api";
import { useAsync } from "../hooks";
import { Badge, Button, Empty, ErrorBox, Loading, Panel } from "../ui";

function message(err: unknown): string {
  return err instanceof Error ? err.message : String(err);
}

export default function Approvals() {
  const { data, error, loading, reload } = useAsync(() => api.approvals());
  const [inspection, setInspection] = useState<{ id: string; text: string } | null>(null);
  const [busy, setBusy] = useState<string | null>(null);
  const [actionError, setActionError] = useState<string | null>(null);

  const approvals = data?.approvals ?? [];

  const inspect = async (approval: Approval) => {
    setBusy(`inspect:${approval.id}`);
    setActionError(null);
    try {
      const res = await api.inspectApproval(approval.id);
      setInspection({ id: approval.id, text: res.inspection });
    } catch (err) {
      setActionError(message(err));
    } finally {
      setBusy(null);
    }
  };

  const respond = async (approval: Approval, option: string) => {
    setBusy(`respond:${approval.id}`);
    setActionError(null);
    try {
      await api.respondApproval(approval.id, option);
      setInspection(null);
      reload();
    } catch (err) {
      setActionError(message(err));
    } finally {
      setBusy(null);
    }
  };

  return (
    <Panel
      icon={Inbox}
      bleed
      title="Pending approvals"
      subtitle={
        data
          ? `${approvals.length} pending · fetched ${when(data.fetchedAt)}`
          : "Reading `sbx policy approval ls --json`"
      }
    >
      {loading && !data ? <Loading /> : null}
      {error ? <ErrorBox message={error} onRetry={reload} /> : null}
      {actionError ? <ErrorBox title="Approval failed" message={actionError} /> : null}

      {data && approvals.length === 0 ? (
        <Empty>No pending approvals. Blocked requests that need a decision appear here.</Empty>
      ) : null}

      {approvals.length > 0 ? (
        <div className="w-full overflow-x-auto">
          <table className="grid">
            <thead>
              <tr>
                <th>Request</th>
                <th>Sandbox</th>
                <th>Created</th>
                <th>Options</th>
              </tr>
            </thead>
            <tbody>
              {approvals.map((approval) => (
                <tr key={approval.id}>
                  <td className="max-w-[30rem]">
                    <div className="font-mono text-xs text-ink">{approval.title || "—"}</div>
                    <div className="mt-0.5 font-mono text-[10px] text-muted">{approval.id}</div>
                    {approval.detail ? (
                      <p className="mt-1 text-[11px] whitespace-pre-wrap text-muted">
                        {approval.detail}
                      </p>
                    ) : null}
                  </td>
                  <td className="font-mono text-muted">{approval.sandbox_name || "—"}</td>
                  <td className="whitespace-nowrap text-muted">{when(approval.created_at)}</td>
                  <td>
                    <div className="flex flex-wrap items-center gap-1">
                      <Button
                        ariaLabel={`Inspect ${approval.id}`}
                        disabled={busy === `inspect:${approval.id}`}
                        onClick={() => inspect(approval)}
                      >
                        <Eye size={11} aria-hidden />
                        {busy === `inspect:${approval.id}` ? "Inspecting…" : "Inspect"}
                      </Button>
                      {approval.options.map((option) => (
                        <Button
                          key={option.id}
                          ariaLabel={`${option.label} ${approval.id}`}
                          variant={option.id === "dismiss" ? "destructive" : "primary"}
                          disabled={busy === `respond:${approval.id}`}
                          onClick={() => respond(approval, option.id)}
                        >
                          {option.id === "dismiss" ? (
                            <X size={11} aria-hidden />
                          ) : (
                            <Check size={11} aria-hidden />
                          )}
                          {option.label || option.id}
                        </Button>
                      ))}
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : null}

      {inspection ? (
        <div className="border-t border-edge px-4 py-3">
          <div className="mb-2 flex items-center justify-between gap-2">
            <Badge tone="info">inspection</Badge>
            <Button onClick={() => setInspection(null)}>Close</Button>
          </div>
          <pre className="overflow-x-auto rounded border border-edge bg-surface px-3 py-2 font-mono text-[11px] whitespace-pre-wrap text-slate-300">
            {inspection.text}
          </pre>
        </div>
      ) : null}
    </Panel>
  );
}
