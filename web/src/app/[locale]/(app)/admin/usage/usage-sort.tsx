import type { ReactElement } from "react";

import type { SortDirection } from "./usage-model";

/** A sortable column header's button (AdminUsage.dc.html): the icon says the order, `name` is its accessible name. */
const ARROWS = {
  none: "M8 9l4-4 4 4M8 15l4 4 4-4",
  desc: "M12 5v14M6 13l6 6 6-6",
  asc: "M12 19V5M6 11l6-6 6 6",
} as const;

export function SortButton({
  label,
  name,
  active,
  onSort,
}: {
  readonly label: string;
  readonly name: string;
  readonly active: SortDirection | null;
  readonly onSort: () => void;
}): ReactElement {
  return (
    <button
      type="button"
      aria-label={name}
      onClick={onSort}
      className={`relative inline-flex min-h-8 cursor-pointer items-center gap-1 border-0 bg-transparent p-0 font-[inherit] text-[12px] font-semibold after:absolute after:-inset-1.5 after:content-[''] ${active ? "text-text" : "text-muted"}`}
    >
      {label}
      <svg
        aria-hidden="true"
        width="12"
        height="12"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth={active ? 2.6 : 2}
        strokeLinecap="round"
        strokeLinejoin="round"
        className={active ? "" : "opacity-50"}
      >
        <path d={ARROWS[active ?? "none"]} />
      </svg>
    </button>
  );
}
