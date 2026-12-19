import type { ReactElement, ReactNode } from "react";

/** Admin.dc.html `.tl-card`: radius 18, 1px `line` border, `surface` fill, padding 24 (16 up to 640 px). */
export const CARD = "box-border rounded-[18px] border border-border bg-surface p-4 min-[641px]:p-6";

/** Admin.dc.html `h1.tl-h1`: Space Grotesk 700, 32 px (30 on a phone), line height 1.1, -0.02em. */
export const H1 =
  "m-0 font-display text-[30px] leading-[1.1] font-bold tracking-[-0.02em] text-text min-[641px]:text-[32px]";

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
