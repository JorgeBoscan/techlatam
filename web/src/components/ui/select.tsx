import type { ComponentPropsWithoutRef, ReactElement } from "react";

import { cn } from "./cn";
import { useFieldControlProps } from "./field";

/**
 * A native `<select>` (design-system.md: `appearance: none` with a
 * stroke chevron). Native `select` is keyboard- and screen-reader-
 * correct for free, which is the area rules' preference over a custom
 * listbox.
 */
export function Select({
  className,
  id,
  children,
  ...props
}: Readonly<ComponentPropsWithoutRef<"select">>): ReactElement {
  const fieldProps = useFieldControlProps(id);
  return (
    <div className="relative">
      <select
        className={cn(
          "min-h-11 w-full appearance-none rounded-[8px] border border-border bg-surface px-3 py-2 pr-10 text-sm text-text",
          "focus-visible:outline-2 focus-visible:outline-accent",
          "aria-[invalid=true]:border-danger",
          className,
        )}
        {...fieldProps}
        {...props}
      >
        {children}
      </select>
      <svg
        aria-hidden="true"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth={2}
        strokeLinecap="round"
        strokeLinejoin="round"
        className="pointer-events-none absolute top-1/2 right-3 size-4 -translate-y-1/2 text-muted"
      >
        <path d="m6 9 6 6 6-6" />
      </svg>
    </div>
  );
}
