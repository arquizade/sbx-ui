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

export type SandboxAction = "start" | "stop" | "remove" | "exec" | "run";

export type SandboxActionResponse = {
  ok: boolean;
  name: string;
  action: SandboxAction;
};

export type PolicyMutationResponse = {
  ok: boolean;
  decision: "allow" | "deny";
  sandbox: string;
  hosts: string[];
};

export type PolicyCheckResponse = {
  target: string;
  sandbox: string;
  result: string;
  checkedAt: string;
};

export type ApprovalOption = {
  id: string;
  label: string;
};

export type Approval = {
  id: string;
  sandbox_name: string;
  title: string;
  detail: string;
  created_at: string;
  options: ApprovalOption[];
};

export type ApprovalInspectResponse = {
  approval: Approval;
  inspection: string;
  fetchedAt: string;
};

export type CreateSandboxRequest = {
  agent: string;
  workspace: string;
  name: string;
};

export type CreateEvent =
  | { type: "output"; stream: string; data: string }
  | { type: "done"; name: string }
  | { type: "error"; error: string; kind?: string };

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

async function responseError(res: Response): Promise<ApiError> {
  const text = await res.text();
  let message = text || `HTTP ${res.status}`;
  let kind = "";
  try {
    const parsed = JSON.parse(text) as { error?: string; kind?: string };
    message = parsed.error ?? message;
    kind = parsed.kind ?? "";
  } catch {
    // Non-JSON error body (proxy failure, panic) — keep the raw text.
  }
  return new ApiError(message, res.status, kind);
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, {
    headers: { "content-type": "application/json" },
    ...init,
  });
  if (!res.ok) throw await responseError(res);
  const text = await res.text();
  return (text ? JSON.parse(text) : undefined) as T;
}

function parseSSE(block: string): { event: string; data: string } | null {
  let event = "message";
  const data: string[] = [];
  for (const line of block.split("\n")) {
    if (line.startsWith("event:")) event = line.slice(6).trim();
    else if (line.startsWith("data:")) data.push(line.slice(5).trimStart());
  }
  return data.length > 0 ? { event, data: data.join("\n") } : null;
}

async function createSandboxStream(
  req: CreateSandboxRequest,
  onEvent: (event: CreateEvent) => void,
): Promise<void> {
  const res = await fetch("/api/sandboxes", {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify(req),
  });
  if (!res.ok) throw await responseError(res);
  if (!res.body) throw new ApiError("streaming response unavailable", 0, "stream");

  const reader = res.body.getReader();
  const decoder = new TextDecoder();
  let buffer = "";
  let failure: string | null = null;

  for (;;) {
    const { done, value } = await reader.read();
    if (done) break;
    buffer += decoder.decode(value, { stream: true });
    let split = buffer.indexOf("\n\n");
    while (split >= 0) {
      const parsed = parseSSE(buffer.slice(0, split));
      buffer = buffer.slice(split + 2);
      if (parsed) {
        let payload: unknown;
        try {
          payload = JSON.parse(parsed.data);
        } catch {
          throw new ApiError("invalid stream event", 0, "stream");
        }
        if (parsed.event === "output") {
          const out = payload as { stream?: string; data?: string };
          onEvent({ type: "output", stream: out.stream ?? "stdout", data: out.data ?? "" });
        } else if (parsed.event === "done") {
          const done = payload as { name?: string };
          onEvent({ type: "done", name: done.name ?? req.name });
        } else if (parsed.event === "error") {
          const ev = payload as { error?: string; kind?: string };
          failure = ev.error ?? "create failed";
          onEvent({ type: "error", error: failure, kind: ev.kind });
        }
      }
      split = buffer.indexOf("\n\n");
    }
  }
  if (failure) throw new ApiError(failure, 200, "create");
}

export const api = {
  status: () => request<Status>("/api/status"),

  sandboxes: () =>
    request<{ sandboxes: Sandbox[]; count: number; fetchedAt: string }>("/api/sandboxes"),

  createSandbox: (req: CreateSandboxRequest, onEvent: (event: CreateEvent) => void) =>
    createSandboxStream(req, onEvent),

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

  runSandbox: (name: string) =>
    request<SandboxActionResponse>(`/api/sandboxes/${encodeURIComponent(name)}/run`, {
      method: "POST",
    }),

  policy: () => request<{ rules: Rule[]; fetchedAt: string }>("/api/policy"),

  addPolicyRule: (decision: "allow" | "deny", sandbox: string, hosts: string[]) =>
    request<PolicyMutationResponse>(`/api/policy/${decision}`, {
      method: "POST",
      body: JSON.stringify({ sandbox, hosts }),
    }),

  checkPolicy: (target: string, sandbox: string) => {
    const query = new URLSearchParams({ target, sandbox });
    return request<PolicyCheckResponse>(`/api/policy/check?${query.toString()}`);
  },

  approvals: () => request<{ approvals: Approval[]; fetchedAt: string }>("/api/approvals"),

  inspectApproval: (id: string) =>
    request<ApprovalInspectResponse>(`/api/approvals/${encodeURIComponent(id)}`),

  respondApproval: (id: string, option: string) =>
    request<{ ok: boolean; id: string; option: string }>(
      `/api/approvals/${encodeURIComponent(id)}/respond`,
      { method: "POST", body: JSON.stringify({ option }) },
    ),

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
