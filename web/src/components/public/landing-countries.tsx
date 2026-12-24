"use client";

import { t, tPlural } from "@/i18n/dictionaries";
import { formatNumber } from "@/i18n/format";
import { type Locale, localePath } from "@/i18n/locales";
import { type CountryCard, type LandingStripView, landingStripView } from "@/lib/country-stats/live-views";
import { useLiveCountries } from "@/lib/country-stats/use-live-list";

import { latamDots } from "./latam-map";
import { reveal, staggerDelay } from "./reveal";
import { H2_CLASS } from "./section-heading";

const MAP = latamDots();
// Each dot is a zero-length line with round caps: one short path instead of ~900 circles.
const MAP_PATH = MAP.dots.map(([x, y]) => `M${String(x)} ${String(y)}h0`).join("");
// MainBg.dc.html frames the dots in a 380 × 440 box with about 27 units of air at the top and left.
const MAP_VIEWBOX = "-23 -23 380 440";

// A linked card and a plain-text one (a country this build has no page for) share these classes, so only the element differs.
const CARD =
  "box-border flex min-h-[60px] items-center justify-between rounded-[12px] border border-border bg-surface p-[18px] text-text";

/**
 * "Tech jobs by country" (MainBg.dc.html `#countries`). Every card is a published country with its aggregate
 * eligible-jobs figure (F19: figures only, never a job); the last card links to the index with how many the grid
 * leaves out. `revealed` says which parts were in the built page: the scroll reveal (RevealObserver) sets up once, so a
 * part that appears after a live answer is not marked for it and just shows.
 */
export function LandingCountriesBand({
  locale,
  view,
  built,
}: {
  readonly locale: Locale;
  readonly view: LandingStripView;
  readonly built: LandingStripView;
}): React.ReactElement {
  const inBuild = new Set(built.cards.map((c) => c.iso2));
  const marked = built.cards.length > 0;
  const more = view.more;
  const card = (c: CountryCard, i: number): React.ReactElement => {
    // The arrow says "this goes somewhere": only a linked card has it.
    const jobs = t(locale, "landing", c.path === null ? "countries.jobsPlain" : "countries.jobs", {
      count: formatNumber(locale, c.jobs),
    });
    const body = (
      <>
        <span className="text-base leading-[normal] font-semibold">{c.name}</span>
        <span className="text-[13px] leading-[normal] text-muted">{jobs}</span>
      </>
    );
    const mark = inBuild.has(c.iso2) ? reveal("up", staggerDelay(i, 120, 100, 520)) : {};
    return c.path === null ? (
      <div key={c.iso2} {...mark} className={CARD}>
        {body}
      </div>
    ) : (
      <a key={c.iso2} {...mark} href={c.path} className={CARD}>
        {body}
      </a>
    );
  };
  return (
    <section id="countries" className="relative scroll-mt-[84px] overflow-hidden bg-bg">
      <svg
        aria-hidden="true"
        viewBox={MAP_VIEWBOX}
        className="pointer-events-none absolute top-[6%] right-[2%] h-[88%] w-auto max-[640px]:hidden"
      >
        <path d={MAP_PATH} fill="none" className="stroke-map-dot" strokeWidth="5.2" strokeLinecap="round" />
      </svg>
      <div className="relative z-[1] mx-auto box-content flex max-w-[1200px] flex-col gap-7 px-6 py-14 min-[821px]:py-[88px]">
        <div {...(marked ? reveal("right", 0) : {})} className="flex max-w-[640px] flex-col gap-3">
          <h2 className={H2_CLASS}>{t(locale, "landing", "countries.heading")}</h2>
          <p className="text-lg leading-[1.55] text-muted">{t(locale, "landing", "countries.subtitle")}</p>
        </div>
        <div className="grid gap-3 [grid-template-columns:repeat(auto-fill,minmax(220px,1fr))]">
          {view.cards.map(card)}
          <a
            {...(marked ? reveal("up", staggerDelay(view.cards.length, 120, 100, 520)) : {})}
            href={`${localePath(locale)}/countries`}
            aria-label={
              more > 0
                ? tPlural(locale, "landing", "countries.moreAria", more)
                : t(locale, "landing", "countries.allCountries")
            }
            className="box-border flex min-h-[60px] items-center justify-between rounded-[12px] border border-dashed border-border p-[18px] text-base leading-[normal] font-semibold text-accent-text"
          >
            <span>
              {more > 0
                ? tPlural(locale, "landing", "countries.more", more)
                : t(locale, "landing", "countries.allCountries")}
            </span>
            <span aria-hidden="true">→</span>
          </a>
        </div>
      </div>
    </section>
  );
}

/**
 * The strip on the landing page. Built with `build`; when a valid answer newer than `generated` arrives, the cards,
 * the "+N more" count and the band itself (no published country: no band) follow it, in place.
 */
export function LiveLandingCountries({
  locale,
  build,
  generated,
}: {
  readonly locale: Locale;
  readonly build: LandingStripView;
  readonly generated: string;
}): React.ReactElement | null {
  const live = useLiveCountries(generated);
  const view = live === null ? build : landingStripView(live, locale);
  // No published country: no empty band on the landing.
  return view.cards.length > 0 ? <LandingCountriesBand locale={locale} view={view} built={build} /> : null;
}
