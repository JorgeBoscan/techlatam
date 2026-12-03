import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

// Illustrative country names only — no job counts are fetched here. Live
// country stats come from src/lib/queries/public (WP08), which this
// route group's components may not import outside that boundary
// (plan.md's Structure Decision, C-004). A "See open roles" link avoids
// rendering an invented number.
const COUNTRIES = ["Mexico", "Brazil", "Colombia", "Argentina", "Chile", "Peru", "Uruguay", "Costa Rica"];

export function LandingCountriesTeaser({ locale }: { readonly locale: Locale }): React.ReactElement {
  return (
    <section id="countries" className="scroll-mt-20 border-t border-border bg-panel">
      <div className="mx-auto flex max-w-[1200px] flex-col gap-7 px-5 py-14 sm:px-6 min-[820px]:py-[88px]">
        <div className="flex flex-wrap items-end justify-between gap-4">
          <h2 className="font-display text-[clamp(30px,6.5vw,42px)] leading-[1.1] font-bold tracking-tight text-text">
            {t(locale, "landing", "countries.heading")}
          </h2>
          {/* inline-flex min-h-11 items-center: WP23's tail sweep
              measured this at ~22px tall (below NFR-003's 44px floor). */}
          <a
            href={`/${locale}/countries`}
            className="inline-flex min-h-11 items-center text-[15px] font-semibold text-accent-text"
          >
            {t(locale, "landing", "countries.allLink")}
          </a>
        </div>
        <div className="grid gap-3 [grid-template-columns:repeat(auto-fill,minmax(220px,1fr))]">
          {COUNTRIES.map((name) => (
            <a
              key={name}
              href={`/${locale}/countries`}
              className="flex min-h-15 items-center justify-between rounded-[12px] border border-border bg-surface px-4.5 text-text"
            >
              <span className="text-base font-semibold">{name}</span>
              <span className="text-sm text-muted">{t(locale, "landing", "countries.seeJobs")}</span>
            </a>
          ))}
        </div>
      </div>
    </section>
  );
}
