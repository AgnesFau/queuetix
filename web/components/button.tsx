import type { ComponentProps } from "react";

export const buttonClass =
  "inline-flex h-11 items-center justify-center rounded-lg border border-zinc-300 px-4 font-medium hover:bg-zinc-100 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-foreground disabled:opacity-60 dark:border-zinc-700 dark:hover:bg-zinc-900";

export const primaryButtonClass =
  "inline-flex h-11 items-center justify-center rounded-lg bg-foreground px-4 font-medium text-background hover:opacity-90 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-foreground disabled:opacity-60";

export function Button({ className = "", type = "button", ...props }: ComponentProps<"button">) {
  return <button type={type} className={`${buttonClass} ${className}`} {...props} />;
}
