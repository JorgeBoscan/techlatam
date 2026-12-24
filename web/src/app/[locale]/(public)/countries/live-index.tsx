"use client";

import { t, tPlural } from "@/i18n/dictionaries";
import { formatPercent } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";
import { type CountryCard, type IndexView, indexView } from "@/lib/country-stats/live-views";
import { useLiveCountries } from "@/lib/country-stats/use-live-list";

import { NoNumbersCard } from "../no-numbers-card";

// Both are the same classes: a country this build has no page for is the same card as text, so the only difference
// is the element (a link or a block).
const CARD = "box-border flex flex-col gap-1.5 rounded-[12px] border border-border p-4 text-text";

function Card({ locale, card }: { readonly locale: Locale; readonly card: CountryCard }): React.ReactElement {
  const body = (
    <>
      <strong className="text-[16px]">{card.name}</strong>
      <span className="text-[13px] text-muted">
        {tPlural(locale, "countries", "index.jobsCount", card.jobs)} ·{" "}
        {t(locale, "countries", "index.publishSalary", { percent: formatPercent(locale, card.salaryShare) })}
      </span>
    </>
  );
  return card.path === null ? (
    <div className={CARD}>{body}</div>
  ) : (
    <a href={card.path} className={CARD}>
      {body}
    </a>
  );
}

/** The cards, or the "no numbers" card above an empty grid: drawn from `view`, the build's or the live answer's. */
export function CountriesIndexBody({
  locale,
  view,
}: {
  readonly locale: Locale;
  readonly view: IndexView;
}): React.ReactElement {
  return (
    <>
      {view.hasNumbers ? null : (
        <NoNumbersCard
          heading={t(locale, "countries", "noNumbers.heading")}
          body={t(locale, "countries", "noNumbers.indexBody")}
        />
      )}
      <div className="grid gap-3 [grid-template-columns:repeat(auto-fill,minmax(240px,1fr))]">
        {view.cards.map((card) => (
          <Card key={card.iso2} locale={locale} card={card} />
        ))}
      </div>
    </>
  );
}

/**
 * The countries index below its intro. Built with `build`; when a valid answer newer than `generated` arrives, the cards,
 * their order and membership, and the "no numbers" card follow it, in place (no remount, no reserved space).
 */
export function LiveCountriesIndex({
  locale,
  build,
  generated,
}: {
  readonly locale: Locale;
  readonly build: IndexView;
  readonly generated: string;
}): React.ReactElement {
  const live = useLiveCountries(generated);
  return <CountriesIndexBody locale={locale} view={live === null ? build : indexView(live, locale)} />;
}
