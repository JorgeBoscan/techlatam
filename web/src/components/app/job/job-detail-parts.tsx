"use client";

import type { ReactElement, ReactNode } from "react";

import { cn } from "@/components/ui/cn";
import { t } from "@/i18n/dictionaries";
import { formatDate } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";
import { localePath } from "@/i18n/locales";
import type { components } from "@/types/api";

import { useJobStatus } from "./use-job-status";

type Job = components["schemas"]["Job"];
type Source = components["schemas"]["Source"];

// JobDetail.dc.html draws the header buttons 40 px high and the Apply kit's 48; every button is built at 44 or more
// (maintainer, 2026-12-04). The focus ring is `accent-text`, as the shared controls draw it.
const FOCUS = "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent-text";
const BUTTON_BASE = `inline-flex cursor-pointer items-center justify-center gap-2 border font-semibold whitespace-nowrap ${FOCUS} disabled:cursor-default disabled:opacity-60`;
const SMALL = "min-h-11 rounded-lg px-3.5 py-[9px] text-sm leading-5";
const LARGE = "min-h-12 rounded-xl px-5 py-[13px] text-[15px] leading-5";
const PRIMARY = "border-accent bg-accent text-on-accent";
const SECONDARY = "border-border bg-surface text-text";

export type ButtonSize = "small" | "large";

export function buttonClass(size: ButtonSize, tone: "primary" | "secondary"): string {
  return cn(BUTTON_BASE, size === "small" ? SMALL : LARGE, tone === "primary" ? PRIMARY : SECONDARY);
}

/** `← Back to Today` (desktop) or `← Today` (phone). The padding is an invisible tap area (at least 44 x 44, even for the phone's short "Today"); the layout is the design's. */
export function BackLink({ locale, label }: { readonly locale: Locale; readonly label: string }): ReactElement {
  return (
    <a href={`${localePath(locale)}/today`} className={`-my-3 min-w-11 w-fit py-3 text-sm text-accent-text ${FOCUS}`}>
      <span aria-hidden="true">← </span>
      {label}
    </a>
  );
}

const DESKTOP_KEYS = {
  plain: "detail.source",
  once: "detail.sourceOnce",
  company: "detail.sourceCompany",
} as const;
const PHONE_KEYS = {
  plain: "detail.sourcePhone",
  once: "detail.sourcePhoneOnce",
  company: "detail.sourcePhoneCompany",
} as const;

function sourceVariant(once: boolean, withCompany: boolean): "plain" | "once" | "company" {
  if (withCompany) return "company";
  return once ? "once" : "plain";
}

/**
 * The mono source tag under the title (a dashed `line` border, 11 px). `source` is a required prop and the name,
 * attribution and retrieval date are always rendered: a job on this page cannot lose its source (AGENTS.md, "Always
 * disclose the source"). The render's phone tag leaves the attribution out; the PRD and ARCHITECTURE §11 want the
 * complete source, so the phone keeps it (an allowed difference). `fill` is the phone's tag: it stretches across the
 * phone's width as the render draws it and, by maintainer decision (2026-12-04), drops the "Source:" prefix and lets a
 * long source wrap rather than cut it.
 */
export function JobSourceTag({
  source,
  locale,
  fill = false,
  company,
}: {
  readonly source: Source;
  readonly locale: Locale;
  readonly fill?: boolean;
  /** The posting's company, for the form of an ATS posting's line. */
  readonly company?: string;
}): ReactElement {
  // Pinned to UTC: the audience spans many time zones, so no local day is more correct (see SourceBadge).
  const date = formatDate(locale, new Date(source.retrieved_at), { dateStyle: "medium", timeZone: "UTC" });
  // A job board credits itself by its own name, and the server's credit for an ATS posting is "via <Publisher>": either
  // way the line names the publisher once. An ATS posting reads as JobDetail.dc.html draws it, "<Publisher> ·
  // <Company>'s job board", when the company is known.
  const credit = source.attribution.trim().toLowerCase();
  const name = source.name.trim().toLowerCase();
  const viaPublisher = credit === `via ${name}`;
  const once = credit === name || viaPublisher;
  const withCompany = viaPublisher && Boolean(company);
  const key = fill ? PHONE_KEYS[sourceVariant(once, withCompany)] : DESKTOP_KEYS[sourceVariant(once, withCompany)];
  const text = t(locale, "job", key, {
    name: source.name,
    attribution: source.attribution,
    company: company ?? "",
    date,
  });
  return (
    <span
      role="group"
      aria-label={t(locale, "job", "sourceBadge.regionLabel")}
      data-testid="source-tag"
      className={cn(
        "inline-flex max-w-full items-center gap-1.5 rounded-md border border-dashed border-border px-2 py-[3px] font-mono text-[11px] wrap-anywhere text-muted",
        fill ? "w-full" : "w-fit",
      )}
    >
      {text}
    </span>
  );
}

/** The only outbound action on the page: a link to the posting. techlatam never applies for the user. */
export function OpenPostingLink({
  job,
  label,
  size,
  tone = "primary",
}: {
  readonly job: Job;
  readonly label: string;
  readonly size: ButtonSize;
  readonly tone?: "primary" | "secondary";
}): ReactElement {
  return (
    <a href={job.source.url} target="_blank" rel="noopener noreferrer" className={buttonClass(size, tone)}>
      {label}
    </a>
  );
}

/** A button that sets one status (Save on the phone's bar, "Mark as applied" in the Apply kit). */
export function SetStatusButton({
  job,
  target,
  label,
  doneLabel = label,
  size,
  tone = "secondary",
  locale,
}: {
  readonly job: Job;
  readonly target: "saved" | "applied";
  readonly label: string;
  /** Shown once the job already has this status (the button is then disabled). */
  readonly doneLabel?: string;
  readonly size: ButtonSize;
  readonly tone?: "primary" | "secondary";
  readonly locale: Locale;
}): ReactElement {
  const { status, setStatus, isPending, isError } = useJobStatus(job);
  return (
    <>
      <button
        type="button"
        disabled={isPending || status === target}
        onClick={() => {
          setStatus(target);
        }}
        className={buttonClass(size, tone)}
      >
        {status === target ? doneLabel : label}
      </button>
      {isError && (
        <p role="alert" className="w-full text-sm text-danger">
          {t(locale, "job", "card.statusError")}
        </p>
      )}
    </>
  );
}

/** The `surface` card of the design (radius 18, 24 px padding; 16 on a phone). */
export function DetailCard({
  children,
  className,
  phone = false,
}: {
  readonly children: ReactNode;
  readonly className?: string;
  readonly phone?: boolean;
}): ReactElement {
  return (
    <section
      className={cn(
        "min-w-0 rounded-[18px] border border-border bg-surface box-border",
        phone ? "p-4" : "p-6",
        className,
      )}
    >
      {children}
    </section>
  );
}

/** The small caps section label ("From the posting", "Our analysis"): 12 / 700, .08em, `accent-text`. */
export function Eyebrow({ children }: { readonly children: ReactNode }): ReactElement {
  return <h2 className="m-0 text-xs font-bold tracking-[0.08em] text-accent-text uppercase">{children}</h2>;
}
