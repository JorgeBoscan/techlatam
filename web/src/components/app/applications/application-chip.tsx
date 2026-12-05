import type { ReactElement, ReactNode } from "react";

/**
 * The design's `chip` pill (Applications.dc.html "Score 76"): `chip` fill, `muted` 12 px / 500 text, 4 / 10 px
 * padding, fully rounded. The status menu's trigger draws the same pill (`application-status-menu.tsx`).
 */
export const CHIP_CLASSES =
  "inline-flex items-center gap-1.5 rounded-full bg-chip px-2.5 py-1 text-xs leading-[normal] font-medium text-muted";

export function ApplicationChip({ children }: { readonly children: ReactNode }): ReactElement {
  return <span className={CHIP_CLASSES}>{children}</span>;
}

/** The chevron a menu chip carries (Applications.dc.html's language-menu chevron, 12 px). */
export function ChipChevron(): ReactElement {
  return (
    <svg
      aria-hidden="true"
      width="12"
      height="12"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="2.6"
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      <path d="M6 9l6 6 6-6" />
    </svg>
  );
}
