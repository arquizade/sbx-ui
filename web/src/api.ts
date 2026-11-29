// Types returned by the Go API, plus the fetch helpers for them.

export type Sandbox = {
  name: string;
  id: string;
  agent: string;
  status: string;
  last_used_at: string;
  mounts: string[];
  workspaces: string[];
  created_at: string;
};

export type Rule = {
  id: string;
  name: string;
  policy_id: string;
  scope: string;
  applies_to: string;
  resource_type: string;
  decision: string;
  resources: string[];
  origin: string;
  layer: string;
  status: string;
  editable: boolean;
  provenance: { created_via: string } | null;
  actions: string[];
};

export type ActivityEntry = Record<string, unknown>;

export type Status = {
  ok: boolean;
  uiVersion: string;
  version?: string;
  binary: string;
  cloud: boolean;
  settingsPath: string;
  error?: string;
  kind?: string;
  checkedAt: string;
};

export type Settings = {
  binary: string;
  cloud: boolean;
  timeoutSeconds: number;
};

export type SettingsResponse = {
  settings: Settings;
  path: string;
  uiVersion: string;
};

export type SandboxAction = "start" | "stop" | "remove" | "exec";

export type SandboxActionResponse = {
  ok: boolean;
  name: string;
  action: SandboxAction;
};

export class ApiError extends Error {
  readonly status: number;
  readonly kind: string;

  constructor(message: string, status: number, kind: string) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.kind = kind;
  }
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, {
    headers: { "content-type": "application/json" },
    ...init,
  });
  const text = await res.text();
  if (!res.ok) {
    let message = text || `HTTP ${res.status}`;
    let kind = "";
    try {
      const parsed = JSON.parse(text) as { error?: string; kind?: string };
      message = parsed.error ?? message;
      kind = parsed.kind ?? "";
    } catch {
      // Non-JSON error body (proxy failure, panic) — keep the raw text.
    }
    throw new ApiError(message, res.status, kind);
  }
  return (text ? JSON.parse(text) : undefined) as T;
}

export const api = {
  status: () => request<Status>("/api/status"),

  sandboxes: () =>
    request<{ sandboxes: Sandbox[]; count: number; fetchedAt: string }>("/api/sandboxes"),

  startSandbox: (name: string) =>
    request<SandboxActionResponse>(`/api/sandboxes/${encodeURIComponent(name)}/start`, {
      method: "POST",
    }),

  stopSandbox: (name: string) =>
    request<SandboxActionResponse>(`/api/sandboxes/${encodeURIComponent(name)}/stop`, {
      method: "POST",
    }),

  removeSandbox: (name: string) =>
    request<SandboxActionResponse>(`/api/sandboxes/${encodeURIComponent(name)}/remove`, {
      method: "POST",
    }),

  execSandbox: (name: string) =>
    request<SandboxActionResponse>(`/api/sandboxes/${encodeURIComponent(name)}/exec`, {
      method: "POST",
    }),

  policy: () => request<{ rules: Rule[]; fetchedAt: string }>("/api/policy"),

  activity: () =>
    request<{
      allowed: ActivityEntry[];
      blocked: ActivityEntry[];
      fetchedAt: string;
    }>("/api/activity"),

  getSettings: () => request<SettingsResponse>("/api/settings"),

  saveSettings: (s: Settings) =>
    request<SettingsResponse>("/api/settings", {
      method: "PUT",
      body: JSON.stringify(s),
    }),
};

/**
 * `sbx --version` reports a full banner including a commit hash. The header only
 * has room for the version number, so extract it and keep the banner for the
 * tooltip.
 */
export function shortVersion(banner?: string): string {
  if (!banner) return "";
  const match = banner.match(/v\d+\.\d+\.\d+\S*/);
  return match ? match[0] : banner;
}

/** Renders an sbx RFC3339 timestamp as a compact local date/time. */
export function when(iso?: string): string {
  if (!iso) return "—";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleString(undefined, {
    year: "numeric",
    month: "short",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
  });
}
