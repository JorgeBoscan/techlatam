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
    <div className="relative min-w-0">
      <select
        className={cn(
          // OnboardingPrefs.dc.html `select#ob-country`: radius 10, 44 px high, 40 px right padding, 14 / 500.
          "box-border h-11 w-full min-w-0 cursor-pointer appearance-none rounded-[10px] border border-border bg-surface",
          "pr-10 pl-3 text-sm font-medium text-text focus-visible:outline-2 focus-visible:outline-offset-2",
          "focus-visible:outline-accent-text aria-[invalid=true]:border-danger",
          // Busy or off: the design system's dimmed look (opacity 60, not-allowed), as on the buttons. `aria-disabled`
          // is the busy state that can still hold focus (a request is running); `disabled` is the real thing.
          "disabled:cursor-not-allowed disabled:opacity-60 aria-disabled:cursor-not-allowed aria-disabled:opacity-60",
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
        strokeWidth={2.4}
        strokeLinecap="round"
        strokeLinejoin="round"
        className="pointer-events-none absolute top-1/2 right-[14px] size-[14px] -translate-y-1/2 text-muted"
      >
        <path d="m6 9 6 6 6-6" />
      </svg>
    </div>
  );
}
