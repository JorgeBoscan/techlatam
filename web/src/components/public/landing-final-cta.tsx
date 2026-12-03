import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

export function LandingFinalCta({ locale }: { readonly locale: Locale }): React.ReactElement {
  return (
    <section className="bg-bg">
      <div className="mx-auto max-w-[1200px] px-5 pb-14 sm:px-6 min-[820px]:pb-[88px]">
        <div className="flex flex-wrap items-center justify-between gap-6 rounded-[18px] bg-accent px-6 py-9 text-on-accent min-[820px]:px-10">
          <div className="flex max-w-[620px] flex-col gap-2.5">
            <h2 className="font-display text-[38px] leading-[1.1] font-bold tracking-tight">
              {t(locale, "landing", "finalCta.heading")}
            </h2>
            <p className="text-[17px] leading-snug opacity-90">{t(locale, "landing", "finalCta.body")}</p>
          </div>
          <a
            href={`/${locale}/sign-in`}
            className="inline-flex min-h-13 items-center rounded-[12px] bg-surface px-5 py-3.5 text-base font-bold text-accent-deep"
          >
            {t(locale, "landing", "finalCta.cta")}
          </a>
        </div>
      </div>
    </section>
  );
}
