import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import { reveal } from "./reveal";
import { H2_CLASS } from "./section-heading";

const RINGS = [45, 90, 135, 180, 225] as const;

export function LandingFinalCta({ locale }: { readonly locale: Locale }): React.ReactElement {
  return (
    <section className="bg-bg">
      <div className="mx-auto box-content max-w-[1200px] px-6 py-[88px]">
        <div
          {...reveal("up", 0)}
          className="relative flex flex-wrap items-center justify-between gap-6 overflow-hidden rounded-[18px] bg-accent px-10 py-14 text-on-accent"
        >
          <svg
            aria-hidden="true"
            viewBox="0 0 300 300"
            overflow="visible"
            className="pointer-events-none absolute top-0 right-0 aspect-square h-full w-auto overflow-visible opacity-[0.22]"
          >
            <g fill="none" stroke="currentColor" strokeWidth="2">
              {RINGS.map((r) => (
                <circle key={r} cx="230" cy="150" r={r} vectorEffect="non-scaling-stroke" />
              ))}
            </g>
          </svg>
          <div className="relative flex max-w-[620px] flex-col gap-2.5">
            <h2 className={H2_CLASS}>{t(locale, "landing", "finalCta.heading")}</h2>
            <p className="text-[17px] leading-[1.5] opacity-90">{t(locale, "landing", "finalCta.body")}</p>
          </div>
          <a
            href={`/${locale}/sign-in`}
            className="relative inline-flex min-h-[52px] items-center rounded-[12px] bg-on-accent px-[22px] py-[15px] text-base leading-[normal] font-bold text-accent-deep"
          >
            {t(locale, "landing", "finalCta.cta")}
          </a>
        </div>
      </div>
    </section>
  );
}
