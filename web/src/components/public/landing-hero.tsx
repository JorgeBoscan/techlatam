import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

/**
 * The hero (T035). `HeroVisual` is a static, illustrative stand-in for
 * the design's animated five-scene WebGL demo (docs/design/pages/Main.dc.html):
 * that demo's s1/s3/s4 scenes render fictitious job cards ("Senior Backend
 * Engineer", "Company A", a score of 82…). C-004 forbids job titles,
 * descriptions or links on any public page with no "it's only an
 * illustration" exception — a visitor cannot tell a mocked job card from
 * a real one — so the PRD wins here (area rules) and this page never
 * names a role, a company or a score. See this WP's handover note.
 */
export function LandingHero({ locale }: { readonly locale: Locale }): React.ReactElement {
  return (
    <section className="bg-bg">
      <div className="mx-auto grid max-w-[1200px] gap-8 px-5 py-10 sm:px-6 min-[1000px]:grid-cols-[1.05fr_1fr] min-[1000px]:items-stretch min-[1000px]:py-16">
        <div className="flex min-w-0 flex-col justify-center gap-6 rounded-[18px] border border-border bg-panel p-6 min-[820px]:p-10 min-[1000px]:border-0 min-[1000px]:bg-transparent min-[1000px]:p-0">
          <span className="inline-flex w-fit items-center gap-2 rounded-full border border-border bg-surface px-3 py-1.5 text-[13px] font-medium text-muted">
            <span aria-hidden="true" className="h-2 w-2 rounded-full bg-accent" />
            {t(locale, "landing", "hero.eyebrow")}
          </span>
          <h1 className="font-display text-[clamp(38px,9vw,60px)] leading-[1.02] font-bold tracking-tight text-text">
            {t(locale, "landing", "hero.headingPrefix")}
            <span className="text-accent-text">{t(locale, "landing", "hero.headingAccent")}</span>
            {t(locale, "landing", "hero.headingSuffix")}
          </h1>
          <p className="max-w-[540px] text-lg leading-relaxed text-muted">{t(locale, "landing", "hero.body")}</p>
          <div className="flex flex-wrap gap-3">
            <a
              href={`/${locale}/sign-in`}
              className="inline-flex min-h-13 items-center gap-2.5 rounded-[12px] bg-accent px-5 py-3.5 text-base font-semibold text-on-accent"
            >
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
              {t(locale, "landing", "hero.ctaSignIn")}
            </a>
            <a
              href="#ai"
              className="inline-flex min-h-13 items-center rounded-[12px] border border-border bg-surface px-5 py-3.5 text-base font-semibold text-text"
            >
              {t(locale, "landing", "hero.ctaConnectAi")}
            </a>
          </div>
          <div className="flex flex-wrap gap-x-5 gap-y-2.5 text-sm text-muted">
            <CheckItem text={t(locale, "landing", "hero.checkNoCv")} />
            <CheckItem text={t(locale, "landing", "hero.checkNoTrackers")} />
            <CheckItem text={t(locale, "landing", "hero.checkNoAutoApply")} />
          </div>
        </div>
        <HeroVisual label={t(locale, "landing", "hero.visualLabel")} />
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

function HeroVisual({ label }: { readonly label: string }): React.ReactElement {
  return (
    <div
      role="img"
      aria-label={label}
      className="flex min-h-[320px] items-center justify-center rounded-[18px] border border-border bg-panel p-8 min-[640px]:min-h-[420px]"
    >
      <svg aria-hidden="true" viewBox="0 0 220 220" className="h-full max-h-[320px] w-full max-w-[320px] text-border">
        <circle cx="110" cy="110" r="96" fill="none" stroke="currentColor" strokeWidth="1.2" />
        <ellipse cx="110" cy="110" rx="40" ry="96" fill="none" stroke="currentColor" strokeWidth="1.2" />
        <ellipse cx="110" cy="110" rx="68" ry="96" fill="none" stroke="currentColor" strokeWidth="1.2" />
        <line x1="14" y1="110" x2="206" y2="110" stroke="currentColor" strokeWidth="1.2" />
        <g
          className="text-accent"
          fill="none"
          stroke="currentColor"
          strokeWidth="2"
          strokeLinecap="round"
          strokeDasharray="2 7"
        >
          <path d="M55 60 Q 85 110 100 150" />
          <path d="M160 55 Q 125 95 100 152" />
        </g>
        <g className="text-accent" fill="currentColor">
          <circle cx="55" cy="60" r="4" />
          <circle cx="160" cy="55" r="4" />
          <circle cx="100" cy="152" r="7" />
        </g>
      </svg>
    </div>
  );
}
