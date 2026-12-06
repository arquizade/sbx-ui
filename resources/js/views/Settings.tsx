import { useEffect, useState } from "react";
import { FileJson2, Info, Terminal } from "lucide-react";
import { api } from "../api";
import type { Settings } from "../api";
import { useAsync } from "../hooks";
import { Button, ErrorBox, Loading, Panel } from "../ui";
import { Input } from "../components/ui/input";

export default function SettingsView() {
  const { data, error, loading, reload } = useAsync(() => api.getSettings());
  const [draft, setDraft] = useState<Settings | null>(null);
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState<string | null>(null);
  const [saved, setSaved] = useState<string | null>(null);

  useEffect(() => {
    if (data) setDraft((current) => current ?? data.settings);
  }, [data]);

  // The controls only render once draft exists, so it is non-null here.
  const update = (patch: Partial<Settings>) => {
    setSaved(null);
    setDraft((current) => ({ ...(current as Settings), ...patch }));
  };

  const save = async (settings: Settings) => {
    setSaving(true);
    setSaveError(null);
    try {
      const res = await api.saveSettings(settings);
      setDraft(res.settings);
      setSaved(new Date().toLocaleTimeString());
      reload();
    } catch (err) {
      setSaveError(err instanceof Error ? err.message : String(err));
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="grid max-w-3xl gap-4 px-4">
      <Panel
        icon={Terminal}
        title="CLI"
        subtitle="How the server invokes Docker Sandboxes. Changes apply to the next request; no restart needed."
      >
        {loading && !data ? <Loading /> : null}
        {error ? <ErrorBox message={error} onRetry={reload} /> : null}

        {draft ? (
          <div className="grid gap-4 px-4 py-4">
            <label className="grid gap-1.5">
              <span className="text-xs font-medium text-ink">Binary</span>
              <Input
                type="text"
                value={draft.binary}
                onChange={(e) => update({ binary: e.target.value })}
                placeholder="sbx"
                spellCheck={false}
                className="font-mono"
              />
              <span className="text-[11px] text-muted">
                Name on <code className="font-mono">PATH</code> or an absolute path, e.g.{" "}
                <code className="font-mono">/opt/homebrew/bin/sbx</code>.
              </span>
            </label>

            <label className="grid gap-1.5">
              <span className="text-xs font-medium text-ink">Command timeout (seconds)</span>
              <Input
                type="number"
                min={1}
                max={300}
                value={draft.timeoutSeconds}
                onChange={(e) => update({ timeoutSeconds: Number(e.target.value) || 0 })}
                className="max-w-32 font-mono"
              />
              <span className="text-[11px] text-muted">
                1–300. Each request gets its own deadline; on expiry the command is sent SIGTERM and
                the UI reports a timeout.
              </span>
            </label>

            <label className="flex items-start gap-2.5">
              <input
                type="checkbox"
                checked={draft.cloud}
                onChange={(e) => update({ cloud: e.target.checked })}
                className="mt-0.5 h-3.5 w-3.5 rounded border-edge bg-surface accent-emerald-500"
              />
              <span>
                <span className="text-xs font-medium text-ink">Use Docker Cloud</span>
                <span className="mt-0.5 block text-[11px] text-muted">
                  Adds the global <code className="font-mono">--cloud</code> flag to every command.
                </span>
              </span>
            </label>

            {saveError ? (
              <div className="rounded-md border border-rose-500/30 bg-rose-500/5 px-3 py-2 text-xs text-rose-200">
                {saveError}
              </div>
            ) : null}

            <div className="flex items-center gap-3 border-t border-edge pt-3">
              <Button variant="primary" onClick={() => save(draft)} disabled={saving}>
                {saving ? "Saving…" : "Save settings"}
              </Button>
              <Button
                onClick={() => {
                  // The form only renders once data has loaded.
                  setDraft(data!.settings);
                  setSaved(null);
                  setSaveError(null);
                }}
                disabled={saving}
              >
                Discard changes
              </Button>
              {saved ? (
                <span className="text-[11px] text-emerald-300">Saved at {saved}</span>
              ) : null}
            </div>
          </div>
        ) : null}
      </Panel>

      <Panel
        icon={FileJson2}
        title="Settings file"
        subtitle="Written atomically; edit by hand if you prefer."
      >
        <pre className="overflow-x-auto px-4 py-3 font-mono text-[11px] text-muted">
          {data?.path || "—"}
        </pre>
      </Panel>

      <Panel
        icon={Info}
        title="About"
        subtitle="Version of this UI, embedded in the sbx-ui binary."
      >
        <dl className="flex items-center gap-3 px-4 py-3 text-xs">
          <dt className="w-20 text-muted">Version</dt>
          <dd className="font-mono text-ink">{data?.uiVersion ? `v${data.uiVersion}` : "—"}</dd>
        </dl>
      </Panel>
    </div>
  );
}
