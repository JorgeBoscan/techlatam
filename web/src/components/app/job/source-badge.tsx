import type { ReactElement } from "react";

import { t } from "@/i18n/dictionaries";
import { formatDate } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";
import type { components } from "@/types/api";

type Source = components["schemas"]["Source"];

/**
 * The source disclosure the charter requires on every job, anywhere it
 * appears (FR-035; `AGENTS.md` "Always disclose the source";
 * ARCHITECTURE §11). `source` is a required prop — not optional, and
 * never behind a `showSource`-style flag — so there is no way to call
 * this component, or anything built on it (`JobCard`, the detail view),
 * without the source rendering. Do not add an optional prop here to
 * make the badge skippable; that is the exact exception this component
 * exists to foreclose.
 *
 * Names only, never a logo (ARCHITECTURE §12: "source badges without
 * board logos unless permitted — Remote OK forbids its logo"). A
 * source's logo is that board's property, under its own usage terms
 * this project has not cleared for any source; the plain text of its
 * name needs no such clearance and is exactly what `source.v1.json`'s
 * `name`/`attribution` fields already guarantee. Do not add a logo
 * asset here as a visual upgrade later.
 */
export function SourceBadge({ source, locale }: { readonly source: Source; readonly locale: Locale }): ReactElement {
  // `timeZone: "UTC"` pins the displayed date to the instant the
  // contract carries, rather than the viewer's local midnight rolling
  // it to the day before or after — the audience spans many LATAM time
  // zones, so there is no single "local" day that is more correct here.
  const retrieved = formatDate(locale, new Date(source.retrieved_at), { dateStyle: "medium", timeZone: "UTC" });

  return (
    <div
      aria-label={t(locale, "job", "sourceBadge.regionLabel")}
      className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted"
    >
      <a
        href={source.url}
        target="_blank"
        rel="noopener noreferrer"
        aria-label={t(locale, "job", "sourceBadge.viewOn", { name: source.name })}
        title={source.name}
        className="min-h-11 max-w-[220px] truncate py-1 font-medium text-accent-text underline-offset-2 hover:underline"
      >
        {source.name}
        <span aria-hidden="true"> ↗</span>
      </a>
      <span className="truncate">{source.attribution}</span>
      <span>· {t(locale, "job", "sourceBadge.lastChecked", { date: retrieved })}</span>
    </div>
  );
}

const MINUTE_MS = 60_000;
const HOUR_MS = 60 * MINUTE_MS;
const DAY_MS = 24 * HOUR_MS;

/** "checked 2 h ago": minutes under an hour, hours under a day, days after (the design's "checked 2 h ago"). */
function checkedAgo(locale: Locale, retrievedAt: string, now: number): string {
  const age = Math.max(0, now - new Date(retrievedAt).getTime());
  if (age < HOUR_MS)
    return t(locale, "today", "card.checkedMinutes", { count: Math.max(1, Math.floor(age / MINUTE_MS)) });
  if (age < DAY_MS) return t(locale, "today", "card.checkedHours", { count: Math.floor(age / HOUR_MS) });
  return t(locale, "today", "card.checkedDays", { count: Math.floor(age / DAY_MS) });
}

/**
 * The source disclosure as Today.dc.html draws it (the job card's tag): a dashed `line` border, 11 px, "via Greenhouse ·
 * checked 2 h ago" (a job the user added reads "Added by you, from example.org"). `source` is a required prop, not
 * optional and never behind a flag: no call to this component, or to `JobCard` built on it, can leave the source out.
 * `compact` is the phone card's tag, the attribution alone.
 *
 * Names only, never a logo (ARCHITECTURE §12: Remote OK forbids its logo). Do not add one here.
 */
export function SourceTag({
  source,
  locale,
  compact = false,
  now = Date.now(),
}: {
  readonly source: Source;
  readonly locale: Locale;
  readonly compact?: boolean;
  /** The clock the age is measured against; only a test passes it. */
  readonly now?: number;
}): ReactElement {
  let text = source.attribution;
  if (source.type === "user_added") {
    text = t(locale, "today", "card.userAdded", { attribution: source.attribution, name: source.name });
  } else if (!compact) {
    text = `${source.attribution} · ${checkedAgo(locale, source.retrieved_at, now)}`;
  }

  return (
    <span
      data-testid="source-tag"
      className="inline-flex w-fit max-w-full items-center gap-1.5 rounded-md border border-dashed border-border px-2 py-[3px] font-mono text-[11px] wrap-anywhere text-muted"
    >
      {text}
    </span>
  );
}
