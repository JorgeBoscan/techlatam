import type { ReactElement } from "react";

/**
 * The "Loading more…" line under a list that grows on scroll (design-system.md, "Lists that grow"): a spinning arc
 * and the label, announced politely. Today's job list and the admin Users table both use it.
 */
export function LoadingMoreStatus({ label }: { readonly label: string }): ReactElement {
  return (
    <p
      role="status"
      aria-live="polite"
      className="m-0 flex items-center justify-center gap-2.5 pt-1 pb-2 text-sm text-muted"
    >
      <svg
        aria-hidden="true"
        width="18"
        height="18"
        viewBox="0 0 24 24"
        fill="none"
        strokeWidth={2.6}
        strokeLinecap="round"
        className="animate-spin [animation-duration:0.9s] motion-reduce:animate-none"
      >
        <circle cx="12" cy="12" r="9" className="stroke-border" />
        <path d="M12 3a9 9 0 0 1 9 9" className="stroke-muted" />
      </svg>
      {label}
    </p>
  );
}
