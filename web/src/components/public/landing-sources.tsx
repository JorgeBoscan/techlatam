import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import { reveal } from "./reveal";

// Real source names shown here, as PRD §8.2 requires ("always disclose
// the source"). This is not "job text" (C-004): a source's own name is
// not a job title, description or link to a specific posting.
const SOURCES = ["Greenhouse", "Lever", "Ashby", "Get on Board", "Himalayas", "Remote OK", "Jobicy"];

export function LandingSourcesStrip({ locale }: { readonly locale: Locale }): React.ReactElement {
  return (
    <section
      {...reveal("up", 0)}
      aria-label={t(locale, "landing", "sources.ariaLabel")}
      className="border-y border-border bg-panel"
    >
      <div className="mx-auto box-content flex max-w-[1200px] flex-wrap items-center justify-center gap-x-8 gap-y-3 px-6 py-[22px] text-sm leading-[normal] text-muted">
        <span className="font-semibold text-text">{t(locale, "landing", "sources.label")}</span>
        {SOURCES.map((source) => (
          <span key={source}>{source}</span>
        ))}
        {/* The link's box is 44 px tall (NFR-003) and its negative vertical margins give the extra back, so the
            strip keeps the design's height (Landing.md, A3). */}
        <a
          href={`/${locale}/sources`}
          className="-my-3.5 inline-flex min-h-11 items-center font-semibold text-accent-text"
        >
          {t(locale, "landing", "sources.credit")}
        </a>
      </div>
    </section>
  );
}
