/** Shared eyebrow + heading pair used by several landing sections (T035). */
export function SectionHeading({
  eyebrow,
  heading,
}: {
  readonly eyebrow: string;
  readonly heading: string;
}): React.ReactElement {
  return (
    <div className="flex max-w-[640px] flex-col gap-3">
      <span className="text-[13px] font-bold uppercase tracking-[0.08em] text-accent-text">{eyebrow}</span>
      <h2 className="font-display text-[clamp(30px,6.5vw,42px)] leading-[1.1] font-bold tracking-tight text-text">
        {heading}
      </h2>
    </div>
  );
}

/** Neutral/positive pill, optionally struck through (crossed-out ineligible example). */
export function Pill({
  tone,
  text,
  strikethrough = false,
}: {
  readonly tone: "neutral" | "positive";
  readonly text: string;
  readonly strikethrough?: boolean;
}): React.ReactElement {
  return (
    <span
      className={
        tone === "positive"
          ? "inline-flex items-center gap-1.5 rounded-full bg-accent-soft px-3 py-1.5 text-[13px] font-semibold text-accent-text"
          : "inline-flex items-center gap-1.5 rounded-full bg-chip px-3 py-1.5 text-[13px] font-semibold text-muted"
      }
    >
      <span className={strikethrough ? "line-through" : undefined}>{text}</span>
    </span>
  );
}
