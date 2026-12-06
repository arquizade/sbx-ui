import { useState } from "react";
import {
  Activity as ActivityIcon,
  Box,
  Container,
  Inbox,
  Loader2,
  PlugZap,
  RefreshCw,
  Settings2,
  ShieldCheck,
  TriangleAlert,
  Unplug,
} from "lucide-react";
import { api, shortVersion } from "./api";
import { useAsync } from "./hooks";
import { Badge, Button } from "./ui";
import Sandboxes from "./views/Sandboxes";
import Policy from "./views/Policy";
import Approvals from "./views/Approvals";
import Activity from "./views/Activity";
import SettingsView from "./views/Settings";

const TABS = [
  { id: "sandboxes", label: "Sandboxes", icon: Box },
  { id: "policy", label: "Policy", icon: ShieldCheck },
  { id: "approvals", label: "Approvals", icon: Inbox },
  { id: "activity", label: "Activity", icon: ActivityIcon },
  { id: "settings", label: "Settings", icon: Settings2 },
] as const;

type TabId = (typeof TABS)[number]["id"];

export default function App() {
  const [tab, setTab] = useState<TabId>("sandboxes");
  // Bumping the nonce remounts the active view, which refetches it.
  const [nonce, setNonce] = useState(0);
  const status = useAsync(() => api.status());

  const refresh = () => {
    status.reload();
    setNonce((n) => n + 1);
  };

  const connected = status.data?.ok === true;
  const uiVersion = status.data?.uiVersion;

  return (
    <div className="flex min-h-screen flex-col">
      <header className="sticky top-0 z-10 border-b border-edge bg-surface/95 backdrop-blur">
        <div className="grid grid-cols-[1fr_auto_1fr] items-center gap-4 px-4 py-3">
          <div className="flex min-w-0 items-center gap-2">
            <Container size={18} className="shrink-0 text-accent" aria-hidden />
            <span className="font-mono text-base font-bold tracking-tight text-ink">sbx-ui</span>
            {uiVersion ? (
              <span className="rounded bg-white/5 px-1.5 py-0.5 font-mono text-[10px] text-muted ring-1 ring-inset ring-edge">
                v{uiVersion}
              </span>
            ) : null}
          </div>

          <div className="flex items-center justify-center gap-2">
            {status.loading && !status.data ? (
              <Badge tone="muted">
                <Loader2 size={10} className="animate-spin" aria-hidden />
                checking cli
              </Badge>
            ) : connected ? (
              <Badge tone="ok">
                <PlugZap size={10} aria-hidden />
                connected
              </Badge>
            ) : (
              <Badge tone="deny">
                <Unplug size={10} aria-hidden />
                cli unavailable
              </Badge>
            )}
            {status.data?.version ? (
              <span
                className="font-mono text-[11px] whitespace-nowrap text-muted"
                title={status.data.version}
              >
                sbx {shortVersion(status.data.version)}
              </span>
            ) : null}
            {status.data?.cloud ? <Badge tone="info">cloud</Badge> : null}
          </div>

          <div className="flex items-center justify-end gap-3">
            {status.data?.checkedAt ? (
              <span className="hidden text-[11px] text-muted sm:inline">
                checked {new Date(status.data.checkedAt).toLocaleTimeString()}
              </span>
            ) : null}
            <Button onClick={refresh}>
              <RefreshCw
                size={13}
                className={status.loading ? "animate-spin" : undefined}
                aria-hidden
              />
              Refresh
            </Button>
          </div>
        </div>

        <nav className="flex gap-1 px-4">
          {TABS.map((t) => {
            const active = tab === t.id;
            const Icon = t.icon;
            return (
              <button
                key={t.id}
                type="button"
                onClick={() => setTab(t.id)}
                className={`-mb-px flex items-center gap-1.5 border-b-2 px-2.5 py-2 text-xs font-medium transition-colors ${
                  active
                    ? "border-emerald-400 text-ink"
                    : "border-transparent text-muted hover:text-ink"
                }`}
              >
                <Icon size={14} className={active ? "text-emerald-400" : undefined} aria-hidden />
                {t.label}
              </button>
            );
          })}
        </nav>
      </header>

      {status.data && !status.data.ok ? (
        <div className="flex items-start gap-2 border-b border-rose-500/30 bg-rose-500/5 px-4 py-2.5 text-xs">
          <TriangleAlert size={14} className="mt-px shrink-0 text-rose-300" aria-hidden />
          <p>
            <span className="font-semibold text-rose-300">
              {status.data.kind === "not-installed"
                ? "sbx binary not found"
                : "sbx is not responding"}
            </span>{" "}
            <span className="font-mono break-all text-rose-200/80">{status.data.error}</span>
            {status.data.kind === "not-installed" ? (
              <span className="text-muted"> — set the correct path under Settings.</span>
            ) : null}
          </p>
        </div>
      ) : null}

      {/* No horizontal padding here: data views bleed their tables to the window
          edges, so each view owns its own gutter. */}
      <main className="flex-1 py-4">
        {tab === "sandboxes" ? <Sandboxes key={nonce} /> : null}
        {tab === "policy" ? <Policy key={nonce} /> : null}
        {tab === "approvals" ? <Approvals key={nonce} /> : null}
        {tab === "activity" ? <Activity key={nonce} /> : null}
        {tab === "settings" ? <SettingsView key={nonce} /> : null}
      </main>

      <footer className="border-t border-edge px-4 py-2 font-mono text-[10px] text-muted">
        {status.data?.settingsPath ?? ""}
      </footer>
    </div>
  );
}
