import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { localePath } from "@/i18n/locales";

/** F19's call to action: sign in for the ranked list, or connect an AI client. No job data involved — both links are the existing public auth/connect flows. */
export function CountryPageCta({ locale }: { readonly locale: Locale }): React.ReactElement {
  return (
    <div className="flex flex-col gap-3 rounded-[12px] border border-border bg-panel p-5 text-center">
      <h2 className="text-xl font-semibold text-text">{t(locale, "countries", "cta.heading")}</h2>
      <p className="text-sm text-muted">{t(locale, "countries", "cta.body")}</p>
      <div className="flex flex-wrap justify-center gap-3">
        <a
          href={`${localePath(locale)}/sign-in`}
          className="inline-flex min-h-11 items-center rounded-[8px] bg-accent px-4 py-2.5 text-sm font-semibold text-on-accent"
        >
          {t(locale, "countries", "cta.signIn")}
        </a>
        <a
          href={`${localePath(locale)}/connect-ai`}
          className="inline-flex min-h-11 items-center rounded-[8px] border border-border bg-surface px-4 py-2.5 text-sm font-semibold text-text"
        >
          {t(locale, "countries", "cta.connectAi")}
        </a>
      </div>
    </div>
  );
}
