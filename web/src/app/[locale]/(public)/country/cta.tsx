import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { localePath } from "@/i18n/locales";

import { BUTTON_PRIMARY, BUTTON_SECONDARY, CARD_ACCENT_CLASS } from "../content-page";

/** F19's call to action (Country.dc.html): an `accent`-bordered card, sign in for the ranked list or connect an AI client. No job data involved. */
export function CountryPageCta({ locale }: { readonly locale: Locale }): React.ReactElement {
  return (
    <div className={`${CARD_ACCENT_CLASS} flex-[1_1_420px] gap-3.5`}>
      <h2 className="m-0 font-display text-[20px] leading-[1.2] font-bold tracking-[-0.01em] text-text">
        {t(locale, "countries", "cta.heading")}
      </h2>
      <p className="m-0 text-[15px] leading-[1.6] text-muted">{t(locale, "countries", "cta.body")}</p>
      <div className="flex flex-wrap gap-3">
        <a href={`${localePath(locale)}/sign-in`} className={BUTTON_PRIMARY}>
          {t(locale, "countries", "cta.signIn")}
        </a>
        {/* /connect is the Connect your AI page (ConnectAI.dc.html); the old /connect-ai link had no page behind it. */}
        <a href={`${localePath(locale)}/connect`} className={BUTTON_SECONDARY}>
          {t(locale, "countries", "cta.connectAi")}
        </a>
      </div>
    </div>
  );
}
