import { useMemo, useState } from "react";
import { ShieldCheck } from "lucide-react";
import { api, when } from "../api";
import { useAsync } from "../hooks";
import { Badge, Empty, ErrorBox, Filter, Loading, Panel } from "../ui";

const MAX_CHIPS = 3;

const SELECT_CLASS =
  "rounded-md border border-edge bg-surface px-2 py-1.5 text-xs text-ink focus:border-emerald-500/50 focus:ring-1 focus:ring-emerald-500/30 focus:outline-none";

export default function Policy() {
  const { data, error, loading, reload } = useAsync(() => api.policy());
  const [query, setQuery] = useState("");
  const [decision, setDecision] = useState<"all" | "allow" | "deny">("all");
  const [kind, setKind] = useState<"all" | "network" | "filesystem">("all");

  const rules = data?.rules ?? [];

  const visible = useMemo(() => {
    const needle = query.trim().toLowerCase();
    return rules.filter((r) => {
      if (decision !== "all" && r.decision !== decision) return false;
      if (kind === "network" && r.resource_type !== "network") return false;
      if (kind === "filesystem" && !r.resource_type.startsWith("filesystem")) {
        return false;
      }
      if (!needle) return true;
      return [r.name, r.id, r.resource_type, r.applies_to, ...r.resources]
        .join(" ")
        .toLowerCase()
        .includes(needle);
    });
  }, [rules, query, decision, kind]);

  const allows = rules.filter((r) => r.decision === "allow").length;
  const denies = rules.length - allows;

  return (
    <Panel
      icon={ShieldCheck}
      bleed
      title="Policy rules"
      subtitle={
        data
          ? `${rules.length} rules · ${allows} allow · ${denies} deny · fetched ${when(data.fetchedAt)}`
          : "Reading `sbx policy ls --json`"
      }
      actions={
        <div className="flex items-center gap-2">
          <select
            value={decision}
            onChange={(e) => setDecision(e.target.value as typeof decision)}
            className={SELECT_CLASS}
            aria-label="Filter by decision"
          >
            <option value="all">All decisions</option>
            <option value="allow">Allow</option>
            <option value="deny">Deny</option>
          </select>
          <select
            value={kind}
            onChange={(e) => setKind(e.target.value as typeof kind)}
            className={SELECT_CLASS}
            aria-label="Filter by resource type"
          >
            <option value="all">All types</option>
            <option value="network">Network</option>
            <option value="filesystem">Filesystem</option>
          </select>
          <Filter value={query} onChange={setQuery} placeholder="Filter rules…" />
        </div>
      }
    >
      {loading && !data ? <Loading /> : null}
      {error ? <ErrorBox message={error} onRetry={reload} /> : null}

      {data && visible.length === 0 ? (
        <Empty>
          {rules.length === 0 ? "No policy rules defined." : "No rule matches these filters."}
        </Empty>
      ) : null}

      {visible.length > 0 ? (
        <div className="w-full overflow-x-auto">
          <table className="grid">
            <thead>
              <tr>
                <th>Decision</th>
                <th>Rule</th>
                <th>Type</th>
                <th>Scope</th>
                <th>Resources</th>
                <th>Source</th>
                <th>Status</th>
              </tr>
            </thead>
            <tbody>
              {visible.map((r) => {
                const chips = r.resources.slice(0, MAX_CHIPS);
                const extra = r.resources.length - chips.length;
                return (
                  <tr key={r.id || r.name}>
                    <td>
                      <Badge tone={r.decision === "allow" ? "ok" : "deny"}>
                        {r.decision || "—"}
                      </Badge>
                    </td>
                    <td>
                      <div className="font-mono text-ink">{r.name || r.id}</div>
                      <div className="font-mono text-[10px] text-muted">{r.id}</div>
                    </td>
                    <td className="whitespace-nowrap">
                      <span className="font-mono text-[11px] text-muted">
                        {r.resource_type || "—"}
                      </span>
                    </td>
                    <td className="whitespace-nowrap text-muted">
                      {r.scope || "—"}
                      {r.applies_to && r.applies_to !== "all" ? (
                        <div className="font-mono text-[10px] text-muted/70">{r.applies_to}</div>
                      ) : null}
                    </td>
                    <td className="max-w-[28rem]">
                      <div className="flex flex-wrap gap-1">
                        {chips.map((res) => (
                          <span
                            key={res}
                            className="rounded bg-white/5 px-1.5 py-0.5 font-mono text-[10px] text-slate-300"
                          >
                            {res}
                          </span>
                        ))}
                        {extra > 0 ? (
                          <details className="contents">
                            <summary className="cursor-pointer list-none rounded bg-white/5 px-1.5 py-0.5 font-mono text-[10px] text-emerald-300 hover:bg-white/10">
                              +{extra} more
                            </summary>
                            <div className="mt-1 flex w-full flex-wrap gap-1">
                              {r.resources.slice(MAX_CHIPS).map((res) => (
                                <span
                                  key={res}
                                  className="rounded bg-white/5 px-1.5 py-0.5 font-mono text-[10px] text-slate-300"
                                >
                                  {res}
                                </span>
                              ))}
                            </div>
                          </details>
                        ) : null}
                        {r.resources.length === 0 ? <span className="text-muted">—</span> : null}
                      </div>
                    </td>
                    <td className="whitespace-nowrap">
                      <span className="text-muted">
                        {r.provenance?.created_via ?? r.origin ?? "—"}
                      </span>
                      {r.editable ? null : (
                        <div className="mt-1">
                          <Badge tone="warn">read-only</Badge>
                        </div>
                      )}
                    </td>
                    <td className="whitespace-nowrap">
                      <Badge tone={r.status === "active" ? "muted" : "warn"}>
                        {r.status || "—"}
                      </Badge>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      ) : null}
    </Panel>
  );
}
