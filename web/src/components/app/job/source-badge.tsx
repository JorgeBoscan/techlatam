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
