import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

// Real source names shown here, as PRD §8.2 requires ("always disclose
// the source"). This is not "job text" (C-004): a source's own name is
// not a job title, description or link to a specific posting.
const SOURCES = ["Greenhouse", "Lever", "Ashby", "Get on Board", "Himalayas", "Remote OK", "Jobicy"];

export function LandingSourcesStrip({ locale }: { readonly locale: Locale }): React.ReactElement {
  return (
    <section aria-label={t(locale, "landing", "sources.label")} className="border-y border-border bg-panel">
      <div className="mx-auto flex max-w-[1200px] flex-wrap items-center justify-center gap-x-8 gap-y-3 px-5 py-5 text-sm text-muted sm:px-6">
        <span className="font-semibold text-text">{t(locale, "landing", "sources.label")}</span>
        {SOURCES.map((source) => (
          <span key={source}>{source}</span>
        ))}
        {/* inline-flex min-h-11 items-center: WP23's tail sweep measured
            this at 20px tall (below NFR-003's 44px floor). */}
        <a href={`/${locale}/sources`} className="inline-flex min-h-11 items-center font-semibold text-accent-text">
          {t(locale, "landing", "sources.credit")}
        </a>
      </div>
    </section>
  );
}
