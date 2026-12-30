import { cn, focusRing } from "@components/ui/cn";

export type ButtonVariant = "default" | "primary" | "danger" | "ghost";

const base =
  "inline-flex min-h-11 select-none items-center justify-center gap-2 whitespace-nowrap rounded-lg border px-4 font-medium text-sm no-underline transition-colors disabled:cursor-not-allowed disabled:opacity-60 data-disabled:cursor-not-allowed data-disabled:opacity-60";

const variants: Record<ButtonVariant, string> = {
  danger: "border-bad-bg bg-bad-bg text-bad hover:border-bad",
  default: "border-btn-border bg-surface text-ink hover:bg-btn-hover hover:text-ink",
  ghost: "border-transparent bg-transparent text-ink hover:bg-btn-hover",
  primary: "border-primary bg-primary text-primary-ink hover:border-primary-hover hover:bg-primary-hover",
};

export function buttonClass(variant: ButtonVariant = "default", className?: string) {
  return cn(base, variants[variant], focusRing, className);
}
