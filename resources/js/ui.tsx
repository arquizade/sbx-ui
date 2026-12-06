import type { ReactNode } from "react";
import { Inbox, Loader2, TriangleAlert, type LucideIcon } from "lucide-react";
import { Button as BaseButton } from "./components/ui/button";
import { Input } from "./components/ui/input";

const TONES = {
  ok: "bg-emerald-500/10 text-emerald-300 ring-emerald-500/30",
  deny: "bg-rose-500/10 text-rose-300 ring-rose-500/30",
  warn: "bg-amber-500/10 text-amber-300 ring-amber-500/30",
  info: "bg-sky-500/10 text-sky-300 ring-sky-500/30",
  muted: "bg-slate-500/10 text-slate-400 ring-slate-500/25",
} as const;

export type Tone = keyof typeof TONES;

export function Badge({ tone = "muted", children }: { tone?: Tone; children: ReactNode }) {
  return (
    <span
      className={`inline-flex items-center gap-1 rounded px-1.5 py-0.5 text-[10px] font-semibold uppercase tracking-wide whitespace-nowrap ring-1 ring-inset ${TONES[tone]}`}
    >
      {children}
    </span>
  );
}

export function Panel({
  title,
  subtitle,
  actions,
  icon: Icon,
  bleed = false,
  children,
}: {
  title: string;
  subtitle?: ReactNode;
  actions?: ReactNode;
  icon?: LucideIcon;
  /** Drop the side borders and rounding so the content spans the whole window. */
  bleed?: boolean;
  children: ReactNode;
}) {
  return (
    <section
      className={`bg-panel/40 ${bleed ? "border-y border-edge" : "rounded-lg border border-edge"}`}
    >
      <header className="flex items-center justify-between gap-4 border-b border-edge px-4 py-3">
        <div>
          <h2 className="flex items-center gap-1.5 text-sm font-semibold text-ink">
            {Icon ? <Icon size={14} className="text-muted" aria-hidden /> : null}
            {title}
          </h2>
          {subtitle ? <p className="mt-0.5 text-xs text-muted">{subtitle}</p> : null}
        </div>
        {actions}
      </header>
      {children}
    </section>
  );
}

export function Loading({ label = "Loading…" }: { label?: string }) {
  return (
    <p
      className="flex items-center justify-center gap-2 px-4 py-10 text-xs text-muted"
      role="status"
    >
      <Loader2 size={14} className="animate-spin" aria-hidden />
      {label}
    </p>
  );
}

export function Empty({ children }: { children: ReactNode }) {
  return (
    <div className="flex flex-col items-center gap-2 px-4 py-12 text-center text-xs text-muted">
      <Inbox size={20} className="text-muted/50" aria-hidden />
      <p>{children}</p>
    </div>
  );
}

export function ErrorBox({
  title = "Request failed",
  message,
  onRetry,
}: {
  title?: string;
  message: string;
  onRetry?: () => void;
}) {
  return (
    <div className="m-4 rounded-md border border-rose-500/30 bg-rose-500/5 px-4 py-3 text-xs">
      <p className="flex items-center gap-1.5 font-semibold text-rose-300">
        <TriangleAlert size={13} aria-hidden />
        {title}
      </p>
      <p className="mt-1 font-mono break-words whitespace-pre-wrap text-rose-200/80">{message}</p>
      {onRetry ? (
        <Button
          onClick={onRetry}
          className="mt-2 border-rose-500/40 text-rose-200 hover:bg-rose-500/10 hover:text-rose-200"
        >
          Retry
        </Button>
      ) : null}
    </div>
  );
}

export function ConfirmDialog({
  title,
  description,
  confirmLabel,
  busyLabel,
  busy,
  error,
  destructive = false,
  onCancel,
  onConfirm,
}: {
  title: string;
  description: ReactNode;
  confirmLabel: string;
  busyLabel: string;
  busy: boolean;
  error: string | null;
  destructive?: boolean;
  onCancel: () => void;
  onConfirm: () => void;
}) {
  return (
    <div className="fixed inset-0 z-50 grid place-items-center bg-black/60 p-4">
      <div
        role="dialog"
        aria-modal="true"
        aria-labelledby="confirm-dialog-title"
        className="w-full max-w-sm rounded-lg border border-edge bg-panel p-4 shadow-2xl"
      >
        <h2 id="confirm-dialog-title" className="text-sm font-semibold text-ink">
          {title}
        </h2>
        <div className="mt-1.5 text-xs leading-relaxed text-muted">{description}</div>
        {error ? (
          <p className="mt-2 rounded border border-rose-500/30 bg-rose-500/5 px-2 py-1.5 font-mono text-[11px] break-words text-rose-200">
            {error}
          </p>
        ) : null}
        <div className="mt-4 flex justify-end gap-2">
          <Button onClick={onCancel} disabled={busy}>
            Cancel
          </Button>
          <Button
            variant={destructive ? "destructive" : "primary"}
            onClick={onConfirm}
            disabled={busy}
          >
            {busy ? busyLabel : confirmLabel}
          </Button>
        </div>
      </div>
    </div>
  );
}

export function Filter({
  value,
  onChange,
  placeholder = "Filter…",
}: {
  value: string;
  onChange: (v: string) => void;
  placeholder?: string;
}) {
  return (
    <Input
      type="search"
      value={value}
      onChange={(e) => onChange(e.target.value)}
      placeholder={placeholder}
      className="w-56"
    />
  );
}

export function Button({
  children,
  onClick,
  disabled,
  variant = "ghost",
  className,
  ariaLabel,
}: {
  children: ReactNode;
  onClick?: () => void;
  disabled?: boolean;
  variant?: "ghost" | "primary" | "destructive";
  className?: string;
  ariaLabel?: string;
}) {
  return (
    <BaseButton
      type="button"
      variant={variant}
      onClick={onClick}
      disabled={disabled}
      className={className}
      aria-label={ariaLabel}
    >
      {children}
    </BaseButton>
  );
}
