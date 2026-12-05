/**
 * The page frame and card shell shared by the public content pages (countries, country, sources, legal, FAQ, how it
 * works). Every designed page (Countries, Country, Sources, Legal `.dc.html`) opens `main.tl-main` the same way: a
 * 1200 px column with padding 40/24 (24/16 on a phone, the 640 px switch) and a 24 px gap. FAQ and How it works have no
 * design file (FR-011), so they use the same frame, the same title block and the same cards.
 */

/** Design card: `surface`, 1 px `line`, radius 18, padding 24 (16 on a phone), no shadow (`.tl-card`). */
const CARD_BASE = "box-border flex flex-col rounded-[18px] border bg-surface p-4 min-[641px]:p-6";
export const CARD_CLASS = `${CARD_BASE} border-border`;

/** The same card with an `accent` border (the Country page's call to action). */
export const CARD_ACCENT_CLASS = `${CARD_BASE} border-accent`;

const BUTTON_BASE =
  "box-border inline-flex min-h-12 items-center justify-center gap-2 rounded-[12px] border px-5 py-[13px] text-[15px] font-semibold whitespace-nowrap";

/** Design primary button: `accent` fill, `onAccent` text, radius 12, padding 13/20, 15/600, min height 48. */
export const BUTTON_PRIMARY = `${BUTTON_BASE} border-accent bg-accent text-on-accent`;

/** Design secondary button: `surface` fill, `line` border, `ink` text, same size. */
export const BUTTON_SECONDARY = `${BUTTON_BASE} border-border bg-surface text-text`;

/** Card and section titles: Space Grotesk 700, 18 px, line height 1.2, -0.01em (`h2` in the designs). */
export const CARD_HEADING_CLASS = "m-0 font-display text-[18px] leading-[1.2] font-bold tracking-[-0.01em] text-text";

/** `h1.tl-h1`: Space Grotesk 700, line height 1.1, -0.02em, 30 px on a phone and `desktopSize` from 641 px up. */
const TITLE_SIZE = new Map([
  [36, "min-[641px]:text-[36px]"],
  [40, "min-[641px]:text-[40px]"],
  [44, "min-[641px]:text-[44px]"],
]);

export function pageTitleClass(desktopSize: 36 | 40 | 44): string {
  return `m-0 font-display text-[30px] leading-[1.1] font-bold tracking-[-0.02em] text-text ${TITLE_SIZE.get(desktopSize) ?? ""}`;
}

export function PageMain({
  children,
  gap = "gap-6",
}: {
  readonly children: React.ReactNode;
  /** The column gap the design uses (24 on most pages, 20 on Countries and Legal). */
  readonly gap?: "gap-5" | "gap-6";
}): React.ReactElement {
  return (
    <div
      className={`mx-auto flex w-full max-w-[1200px] flex-col leading-[normal] px-4 py-6 min-[641px]:px-6 min-[641px]:py-10 ${gap}`}
    >
      {children}
    </div>
  );
}

/** The title block of Sources, Country, FAQ and How it works: h1, a 17 px lead, max 820 wide, gap 10-12. */
export function PageTitleBlock({
  heading,
  intro,
  eyebrow,
  desktopSize = 40,
}: {
  readonly heading: string;
  readonly intro: string;
  readonly eyebrow?: string;
  readonly desktopSize?: 36 | 40 | 44;
}): React.ReactElement {
  return (
    <div className="flex max-w-[820px] flex-col gap-2.5">
      {eyebrow !== undefined && (
        <span className="text-[12px] font-bold uppercase tracking-[0.08em] text-accent-text">{eyebrow}</span>
      )}
      <h1 className={pageTitleClass(desktopSize)}>{heading}</h1>
      <p className="m-0 text-[17px] leading-[1.6] text-muted">{intro}</p>
    </div>
  );
}
