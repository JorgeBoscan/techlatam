import { cn } from "@/components/ui/cn";

/**
 * The logo: text only, all lowercase to match the favicon (maintainer, 2026-12-05): "tech" in ink and "latam" in
 * accent text; the home link's name stays "TechLatam home". Space Grotesk
 * 700, 22 px, letter-spacing -0.01em (design: every header). Live text inside
 * the home link, never an image, so it follows the theme. `min-h-11` keeps the
 * link a 44 px target without changing the bar height (the buttons beside it
 * are 44 px anyway).
 */
export function Wordmark({
  href,
  label,
  className,
}: {
  readonly href: string;
  readonly label: string;
  readonly className?: string;
}): React.ReactElement {
  return (
    <a
      href={href}
      aria-label={label}
      className={cn(
        "flex min-h-11 items-center gap-2.5 font-display text-[22px] font-bold tracking-[-0.01em] text-text",
        className,
      )}
    >
      <span>
        tech<span className="text-accent-text">latam</span>
      </span>
    </a>
  );
}
