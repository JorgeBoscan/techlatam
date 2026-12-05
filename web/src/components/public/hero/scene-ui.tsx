import type { CSSProperties } from "react";

import { css } from "./hero-css";

type Kind = "in" | "pop" | "x" | "dim" | "ring";

/**
 * className and style for an element that plays one of the hero's keyframes:
 * `delay` and `duration` are in seconds (the source's `animation: tl-pop 0.4s ease 0.5s both`).
 */
export function animate(
  kind: Kind,
  delay: number,
  duration: number | undefined,
  className = "",
): { className: string; style: CSSProperties } {
  const style = { "--d": `${String(delay)}s`, ...(duration === undefined ? {} : { "--t": `${String(duration)}s` }) };
  return { className: `${css(kind)} ${className}`.trim(), style: style as CSSProperties };
}

export function CheckIcon({ size = 12 }: { readonly size?: number }): React.ReactElement {
  return (
    <svg
      aria-hidden="true"
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="3"
      strokeLinecap="round"
    >
      <path d="M5 12l5 5 9-10" />
    </svg>
  );
}

const PILL = "inline-flex flex-none items-center gap-1.5 rounded-full px-2.5 py-1 text-xs font-semibold";

/** The source's small rounded label: accent or chip, optionally animated in. */
export function Pill({
  tone = "accent",
  delay,
  children,
}: {
  readonly tone?: "accent" | "chip";
  readonly delay?: number;
  readonly children: React.ReactNode;
}): React.ReactElement {
  const color = tone === "accent" ? "bg-accent-soft text-accent-text" : "bg-chip text-muted";
  if (delay === undefined) {
    return <span className={`${PILL} ${color}`}>{children}</span>;
  }
  return <span {...animate("pop", delay, 0.35, `${PILL} ${color}`)}>{children}</span>;
}

/** The scene's own box: below the counter, above the controls. */
export function SceneFrame({
  justify,
  children,
}: {
  readonly justify: "end" | "center";
  readonly children: React.ReactNode;
}): React.ReactElement {
  return (
    <div
      className={`absolute top-[60px] right-4 bottom-[76px] left-4 flex flex-col items-center gap-3 ${justify === "end" ? "justify-end" : "justify-center"}`}
    >
      {children}
    </div>
  );
}

/** Text with the source's strike-through line drawn across it. */
export function Struck({
  delay,
  lineClass,
  className,
  children,
}: {
  readonly delay: number;
  readonly lineClass: string;
  readonly className: string;
  readonly children: React.ReactNode;
}): React.ReactElement {
  return (
    <span className={`relative self-start ${className}`}>
      {children}
      <span
        aria-hidden="true"
        {...animate("x", delay, 0.45, `absolute top-1/2 right-[-2px] left-[-2px] h-0.5 ${lineClass}`)}
      />
    </span>
  );
}
