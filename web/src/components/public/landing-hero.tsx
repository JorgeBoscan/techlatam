import { messages, t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import { css } from "./hero/hero-css";
import { HeroStage } from "./hero/hero-stage";
import { reveal } from "./reveal";
import { SessionLink } from "./session-link";

/**
 * The landing hero (docs/design/pages/Main.dc.html): a card with the text on one
 * side and the animated demo stage on the other (on a phone the stage comes
 * first). The stage shows illustrative content only: no real job, company or
 * score, and no job links (F19, C-004); see hero/scenes-*.tsx and
 * the hero.json locale files.
 */
export function LandingHero({ locale }: { readonly locale: Locale }): React.ReactElement {
  return (
    <section className="relative overflow-hidden bg-bg">
      <div aria-hidden="true" className={`${css("dots")} pointer-events-none absolute inset-0`} />
      <div className={`${css("hero")} relative z-[1] mx-auto box-content max-w-[1200px] px-6 pt-14 pb-[72px]`}>
        <div
          className={`${css("herogrid")} ${css("herocard")} grid items-stretch overflow-hidden rounded-[18px] border border-border`}
        >
          <div className={`${css("htext")} box-border flex min-w-0 flex-col px-10 pt-10`}>
            <span
              {...reveal("up", 0)}
              className="box-border inline-flex min-h-8 items-center gap-2 self-start rounded-full border border-border bg-surface px-3 py-1.5 text-[13px] font-medium text-muted"
            >
              <span aria-hidden="true" className="h-2 w-2 rounded-full bg-accent" />
              {t(locale, "landing", "hero.eyebrow")}
            </span>
            <div className={`${css("hmid")} flex flex-1 flex-col justify-center gap-6 py-10`}>
              <h1
                {...reveal("up", 100)}
                className={`${css("h1")} m-0 font-display leading-[1.02] font-bold tracking-[-0.03em] text-text`}
              >
                {t(locale, "landing", "hero.headingPrefix")}
                <span className="text-accent-text">{t(locale, "landing", "hero.headingAccent")}</span>
                {t(locale, "landing", "hero.headingSuffix")}
              </h1>
              <p {...reveal("up", 200)} className="m-0 max-w-[540px] text-[19px] leading-[1.55] text-muted">
                {t(locale, "landing", "hero.body")}
              </p>
              <div {...reveal("up", 300)} className="flex flex-wrap gap-3">
                <SessionLink
                  locale={locale}
                  className="box-border inline-flex min-h-[52px] items-center gap-2.5 rounded-[12px] bg-accent px-[22px] py-[15px] text-base font-semibold text-on-accent no-underline"
                  labels={{
                    signedOut: t(locale, "landing", "hero.ctaSignIn"),
                    signedIn: t(locale, "landing", "hero.ctaToday"),
                  }}
                  icon={
                    <svg
                      aria-hidden="true"
                      width="18"
                      height="18"
                      viewBox="0 0 24 24"
                      fill="none"
                      stroke="currentColor"
                      strokeWidth="2"
                    >
                      <circle cx="12" cy="12" r="9" />
                      <path d="M12 12h8" />
                    </svg>
                  }
                />
                <a
                  href="#ai"
                  className="box-border inline-flex min-h-[52px] items-center rounded-[12px] border border-border bg-surface px-[22px] py-[15px] text-base font-semibold text-text no-underline"
                >
                  {t(locale, "landing", "hero.ctaConnectAi")}
                </a>
              </div>
            </div>
            <div
              {...reveal("up", 400)}
              className={`${css("checks")} ${css("hfoot")} box-border flex flex-wrap content-center items-center gap-x-5 gap-y-1.5 text-sm text-muted`}
            >
              <CheckItem text={t(locale, "landing", "hero.checkNoCv")} />
              <CheckItem text={t(locale, "landing", "hero.checkNoTrackers")} />
              <CheckItem text={t(locale, "landing", "hero.checkNoAutoApply")} />
            </div>
          </div>
          <HeroStage copy={messages(locale, "hero")} />
        </div>
      </div>
    </section>
  );
}

function CheckItem({ text }: { readonly text: string }): React.ReactElement {
  return (
    <span className="inline-flex items-center gap-1.5">
      <svg
        aria-hidden="true"
        width="16"
        height="16"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth="2.4"
        className="text-accent-text"
      >
        <path d="M5 12l5 5 9-10" />
      </svg>
      {text}
    </span>
  );
}
