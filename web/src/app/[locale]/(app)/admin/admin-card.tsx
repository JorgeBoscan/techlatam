import type { ReactElement, ReactNode } from "react";

import { PAGE_SECONDARY_BUTTON } from "@/components/ui/button-classes";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

/** Admin.dc.html `.tl-card`: radius 18, 1px `line` border, `surface` fill, padding 24 (16 up to 640 px). */
export const CARD = "box-border rounded-[18px] border border-border bg-surface p-4 min-[641px]:p-6";

/** Admin.dc.html `h1.tl-h1`: Space Grotesk 700, 32 px (30 on a phone), line height 1.1, -0.02em. */
export const H1 =
  "m-0 font-display text-[30px] leading-[1.1] font-bold tracking-[-0.02em] text-text min-[641px]:text-[32px]";

/** The Overview's header row (Admin.dc.html): the title, and the status pair on the right, wrapping under it when short of room. */
export const HEADER_ROW = "flex flex-wrap items-end justify-between gap-3";

/** The status pair: the status chip with the "Refresh configuration" button after it. */
export const HEADER_PAIR = "flex flex-wrap items-center gap-3";

/** The status chip (a pill). */
export const PILL = "inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 text-[12px] font-semibold";

/**
 * The status pair before there is data to show: the same chip and button, hidden, so the header row is as tall and as
 * wide as the settled one and the title is where it will stay (the pair is 44 px tall, which sets the row's height,
 * and wraps under the title at the same widths). The chip's number is a stand-in for the width only.
 */
export function HeaderPairSpace({ locale }: { readonly locale: Locale }): ReactElement {
  // The words are drawn from `data-text` (`before:content-[attr(…)]`), so they take the room they will take but are no
  // text of the page: the frame's text stays the title and the loading line.
  return (
    <div aria-hidden="true" className={`invisible ${HEADER_PAIR}`}>
      <span
        data-text={t(locale, "admin", "status.line", { status: t(locale, "admin", "status.running"), ceiling: "10" })}
        className={`${PILL} before:content-[attr(data-text)]`}
      />
      <span
        data-text={t(locale, "admin", "refresh.button")}
        className={`${PAGE_SECONDARY_BUTTON} before:content-[attr(data-text)]`}
      />
    </div>
  );
}

/** Card `h2`: Space Grotesk 700, 18 px, line 1.2, -0.01em. */
export const H2 = "m-0 font-display text-[18px] leading-[1.2] font-bold tracking-[-0.01em] text-text";

/**
 * A figure card: accent eyebrow (12 / 700, uppercase, .08em), a 28 px Space Grotesk value and a 13 px note. The render
 * leaves the eyebrow and value line heights at `normal`, which is 15 px and 36 px with the fonts we serve; they are
 * pinned so a font change cannot move the card height.
 */
export function Tile({
  label,
  value,
  note,
}: {
  readonly label: string;
  readonly value: string;
  readonly note: string;
}): ReactElement {
  return (
    <div data-tile className={`${CARD} min-w-0 flex-[1_1_200px]`}>
      <div className="flex flex-col gap-1.5">
        <span className="text-[12px] leading-[15px] font-bold tracking-[0.08em] text-accent-text uppercase">
          {label}
        </span>
        <span data-testid="tile-value" className="font-display text-[28px] leading-[36px] font-bold text-text">
          {value}
        </span>
        <p className="m-0 text-[13px] leading-[1.6] text-muted">{note}</p>
      </div>
    </div>
  );
}

export function Row({ gap, children }: { readonly gap: 3 | 4; readonly children: ReactNode }): ReactElement {
  return <div className={`flex flex-wrap ${gap === 3 ? "gap-3" : "gap-4"}`}>{children}</div>;
}
