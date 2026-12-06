import type { ButtonHTMLAttributes } from "react";
import { cva, type VariantProps } from "class-variance-authority";
import { cn } from "@/lib/utils";

// Vendored from shadcn/ui (new-york) and themed to this project's palette
// instead of shadcn's background/primary tokens. New controls are added with
// `bunx shadcn@latest add <name>` and their token classes swapped the same way;
// see "UI components" in docs/explainer.md.
const buttonVariants = cva(
  "inline-flex shrink-0 items-center justify-center gap-1.5 rounded-md border text-xs font-medium whitespace-nowrap transition-colors outline-none focus-visible:ring-1 disabled:pointer-events-none disabled:cursor-not-allowed disabled:opacity-50 [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*='size-'])]:size-3.5",
  {
    variants: {
      variant: {
        ghost: "border-edge bg-transparent text-muted hover:bg-white/5 hover:text-ink",
        primary: "border-emerald-500/40 bg-emerald-500/15 text-emerald-300 hover:bg-emerald-500/25",
        outline: "border-edge bg-transparent text-ink hover:bg-white/5",
        secondary: "border-transparent bg-white/5 text-ink hover:bg-white/10",
        destructive: "border-rose-500/40 bg-rose-500/10 text-rose-200 hover:bg-rose-500/20",
        link: "border-transparent bg-transparent text-emerald-300 underline-offset-4 hover:underline",
      },
      size: {
        default: "px-2.5 py-1.5",
        sm: "px-2 py-1",
        lg: "px-3 py-2",
        icon: "size-7 p-0",
      },
    },
    defaultVariants: { variant: "ghost", size: "default" },
  },
);

export type ButtonProps = ButtonHTMLAttributes<HTMLButtonElement> &
  VariantProps<typeof buttonVariants>;

export function Button({ className, variant, size, ...props }: ButtonProps) {
  return <button className={cn(buttonVariants({ variant, size }), className)} {...props} />;
}
