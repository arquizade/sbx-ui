import { useState } from "react";
import { Activity as ActivityIcon } from "lucide-react";
import { api, when } from "../api";
import type { ActivityEntry } from "../api";
import { useAsync } from "../hooks";
import { Badge, Empty, ErrorBox, Loading, Panel } from "../ui";

// EntryList drops null, undefined and empty values before rendering, so this
// only ever sees real content: strings, scalars and nested objects.
function renderValue(value: unknown): string {
  if (typeof value === "string") return value;
  if (typeof value === "number" || typeof value === "boolean") {
    return String(value);
  }
  try {
    return JSON.stringify(value) as string;
  } catch {
    // Circular or otherwise unstringifiable; String() would only ever yield
    // "[object Object]" here, so say what actually happened.
    return "[unserializable]";
  }
}

function EntryList({ entries }: { entries: ActivityEntry[] }) {
  return (
    <ul className="divide-y divide-edge/60">
      {entries.map((entry, index) => {
        const rows = Object.entries(entry).filter(([, value]) => {
          if (value === null || value === undefined || value === "") return false;
          if (Array.isArray(value) && value.length === 0) return false;
          return true;
        });
        return (
          <li key={index} className="px-4 py-2.5">
            {rows.length === 0 ? (
              <span className="text-xs text-muted">Empty entry</span>
            ) : (
              <dl className="grid grid-cols-[minmax(6rem,10rem)_1fr] gap-x-4 gap-y-1">
                {rows.map(([key, value]) => (
                  <div key={key} className="contents">
                    <dt className="font-mono text-[10px] tracking-wide text-muted uppercase">
                      {key}
                    </dt>
                    <dd className="font-mono text-[11px] break-all text-slate-300">
                      {renderValue(value)}
                    </dd>
                  </div>
                ))}
              </dl>
            )}
          </li>
        );
      })}
    </ul>
  );
}

/**
 * The CLI's per-entry shape for `policy log` is undocumented and varies by
 * attempt kind, so entries render as a generic key/value list rather than a
 * fixed schema that would silently drop fields.
 */
export default function Activity() {
  const { data, error, loading, reload } = useAsync(() => api.activity());
  const [tab, setTab] = useState<"blocked" | "allowed">("blocked");

  const blocked = data?.blocked ?? [];
  const allowed = data?.allowed ?? [];
  const entries = tab === "blocked" ? blocked : allowed;

  return (
    <Panel
      icon={ActivityIcon}
      bleed
      title="Policy activity"
      subtitle={
        data
          ? `${blocked.length} blocked · ${allowed.length} allowed · fetched ${when(data.fetchedAt)}`
          : "Reading `sbx policy log --json`"
      }
      actions={
        <div className="flex gap-1 rounded-md border border-edge p-0.5">
          {(["blocked", "allowed"] as const).map((id) => (
            <button
              key={id}
              type="button"
              onClick={() => setTab(id)}
              className={`rounded px-2 py-1 text-xs font-medium capitalize ${
                tab === id ? "bg-white/10 text-ink" : "text-muted hover:text-ink"
              }`}
            >
              {id}
              <span className="ml-1.5 font-mono text-[10px] text-muted">
                {id === "blocked" ? blocked.length : allowed.length}
              </span>
            </button>
          ))}
        </div>
      }
    >
      {loading && !data ? <Loading /> : null}
      {error ? <ErrorBox message={error} onRetry={reload} /> : null}

      {data ? (
        <div className="border-b border-edge px-4 py-2">
          <Badge tone={tab === "blocked" ? "deny" : "ok"}>
            {tab === "blocked" ? "denied connections" : "permitted connections"}
          </Badge>
        </div>
      ) : null}

      {data && entries.length === 0 ? (
        <Empty>
          {tab === "blocked"
            ? "No blocked connections recorded. Denials appear here as agents try to reach undeclared hosts."
            : "No permitted connections recorded yet."}
        </Empty>
      ) : null}

      {entries.length > 0 ? <EntryList entries={entries} /> : null}
    </Panel>
  );
}
