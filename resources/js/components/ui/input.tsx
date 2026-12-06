import type { InputHTMLAttributes } from "react";
import { cn } from "@/lib/utils";

// Vendored from shadcn/ui and themed to this project's palette.
export function Input({ className, type, ...props }: InputHTMLAttributes<HTMLInputElement>) {
  return (
    <input
      type={type}
      className={cn(
        "w-full min-w-0 rounded-md border border-edge bg-surface px-2.5 py-1.5 text-xs text-ink transition-colors outline-none placeholder:text-muted/70 focus:border-emerald-500/50 focus:ring-1 focus:ring-emerald-500/30 disabled:cursor-not-allowed disabled:opacity-50",
        className,
      )}
      {...props}
    />
  );
}
