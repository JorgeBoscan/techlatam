import type { ReactElement } from "react";

/**
 * `TodayEmpty.dc.html`'s "State: loading" card: three skeleton rows,
 * `aria-hidden` (the surrounding list already carries the live region
 * that announces loading, see `job-list-body.tsx`).
 */
export function LoadingSkeleton(): ReactElement {
  return (
    <div aria-hidden="true" className="flex flex-col gap-3">
      {[0, 1, 2].map((index) => (
        <div key={index} className="h-24 animate-pulse rounded-[18px] border border-border bg-chip" />
      ))}
    </div>
  );
}
