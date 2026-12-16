import { reveal as revealMark, type RevealType } from "./reveal";

/**
 * Shared eyebrow + heading pair used by several landing sections (Main.dc.html: 13/700 caps eyebrow, `.tl-h2`).
 * It joins the scroll reveal only when `reveal` is given (the landing passes "right"), so a page that reuses it is not hidden.
 */
export function SectionHeading({
  eyebrow,
  heading,
  reveal,
}: {
  readonly eyebrow: string;
  readonly heading: string;
  readonly reveal?: RevealType;
}): React.ReactElement {
  return (
    <div {...(reveal && revealMark(reveal, 0))} className="flex max-w-[640px] flex-col gap-3">
      <span className="text-[13px] leading-[normal] font-bold tracking-[0.08em] text-accent-text uppercase">
        {eyebrow}
      </span>
      <h2 className="font-display text-[clamp(30px,6.5vw,42px)] leading-[1.1] font-bold tracking-[-0.02em]">
        {heading}
      </h2>
    </div>
  );
}

/** The design's `.tl-h2` for headings that stand alone (no eyebrow). */
export const H2_CLASS = "font-display text-[clamp(30px,6.5vw,42px)] leading-[1.1] font-bold tracking-[-0.02em]";

/**
 * Section container shared by every landing section below the hero: the design's `.tl-sec` is 88 px
 * above and below, 56 px at 820 px and below, with 24 px at the sides at every width.
 */
export const SECTION_INNER = "mx-auto box-content flex max-w-[1200px] flex-col px-6 py-14 min-[821px]:py-[88px]";

/**
 * Pill with an icon (Main.dc.html "Why techlatam" card 1): a cross for the muted, struck-through
 * case and a check for the accent case. 13/600, padding 6/12, gap 8, never wraps.
 */
export function Pill({
  tone,
  text,
  strikethrough = false,
}: {
  readonly tone: "neutral" | "positive";
  readonly text: string;
  readonly strikethrough?: boolean;
}): React.ReactElement {
  const positive = tone === "positive";
  return (
    <span
      className={
        positive
          ? "inline-flex items-center gap-2 self-center rounded-full bg-accent-soft px-3 py-1.5 text-[13px] leading-[normal] font-semibold whitespace-nowrap text-accent-text"
          : "inline-flex items-center gap-2 self-center rounded-full bg-chip px-3 py-1.5 text-[13px] leading-[normal] font-semibold whitespace-nowrap text-muted"
      }
    >
      <svg
        aria-hidden="true"
        width="14"
        height="14"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth="3"
        strokeLinecap="round"
      >
        <path d={positive ? "M5 12l5 5 9-10" : "M6 6l12 12M18 6L6 18"} />
      </svg>
      <span className={strikethrough ? "line-through" : undefined}>{text}</span>
    </span>
  );
}
