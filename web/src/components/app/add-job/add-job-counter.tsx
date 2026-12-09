import type { ReactElement } from "react";

import { t } from "@/i18n/dictionaries";
import { type Locale, localeToBcp47 } from "@/i18n/locales";
import type { components } from "@/types/api";

type Usage = components["schemas"]["AddedJobsUsage"];

/** A limit the user has run into, from the counter or from a 429. */
export interface ReachedLimit {
  readonly limit: "daily" | "total";
  /** When more can be added; the day boundary is UTC midnight (research.md), so it is known without the server. */
  readonly resetsAt: Date | undefined;
}

function nextUtcMidnight(now: Date): Date {
  return new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), now.getUTCDate() + 1));
}

/** The limit the counter says is reached, or `undefined`. A null limit (an admin) is never reached. */
export function reachedLimit(usage: Usage | undefined, now: Date = new Date()): ReachedLimit | undefined {
  if (!usage) return undefined;
  // The API sends null for "no limit" (an admin); a missing field counts the same.
  if (typeof usage.total_limit === "number" && usage.total >= usage.total_limit)
    return { limit: "total", resetsAt: undefined };
  if (typeof usage.daily_limit === "number" && usage.today >= usage.daily_limit) {
    return { limit: "daily", resetsAt: nextUtcMidnight(now) };
  }
  return undefined;
}

function dailyReachedText(locale: Locale, usage: Usage | undefined, resetsAt: Date | undefined): string {
  const time = resetsAt
    ? new Intl.DateTimeFormat(localeToBcp47(locale), { hour: "numeric", minute: "2-digit" }).format(resetsAt)
    : "";
  return t(locale, "add-job", "counter.dailyReached", {
    today: usage?.today ?? "",
    limit: usage?.daily_limit ?? "",
    time,
  });
}

function counterText(locale: Locale, usage: Usage | undefined, reached: ReachedLimit | undefined): string {
  if (reached?.limit === "total") {
    return t(locale, "add-job", "counter.totalReached", { limit: usage?.total_limit ?? "" });
  }
  if (reached) return dailyReachedText(locale, usage, reached.resetsAt);
  const allowed = t(locale, "add-job", "counter.allowed");
  if (typeof usage?.daily_limit === "number") {
    return `${allowed} ${t(locale, "add-job", "counter.today", { today: usage.today, limit: usage.daily_limit })}`;
  }
  return allowed;
}

/**
 * The 12 px muted line under the notes (AddJob.dc.html): "Only add jobs you're allowed to use." and, for a user with a
 * daily limit, "{n} of {limit} added today." For an admin (null limit) only the first sentence stays. At a limit the
 * whole line is replaced by the limit sentence in the danger color (a state the render doesn't draw, approved
 * 2026-12-05). The line is a live region so the change is announced.
 */
export function AddJobCounter({
  locale,
  usage,
  reached,
  id,
}: {
  readonly locale: Locale;
  readonly usage: Usage | undefined;
  readonly reached: ReachedLimit | undefined;
  readonly id: string;
}): ReactElement {
  return (
    <p
      id={id}
      aria-live="polite"
      data-testid="add-job-counter"
      className={`m-0 text-xs leading-[1.6] ${reached ? "text-danger" : "text-muted"}`}
    >
      {counterText(locale, usage, reached)}
    </p>
  );
}
