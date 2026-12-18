"use client";

import type { ReactElement } from "react";

import { ResumeButton } from "@/components/providers/paused-notice";
import { PAGE_SECONDARY_BUTTON } from "@/components/ui/button-classes";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { usePauseAccount, useSession } from "@/lib/queries/me";

import { CARD, H2 } from "../settings/settings-cards";

/**
 * "Pause my account" (Privacy.dc.html:49, beside Download my data): a card with the heading, a 14 px sentence and a
 * secondary Pause button. Pressing it pauses at once, with no dialog (maintainer, 2026-12-18): the account resumes from
 * the banner or from this card. The paused state is not drawn: it keeps the card, heading and layout, swaps the sentence
 * and offers the primary Resume button of the design system.
 */
export function PauseCard({ locale }: { readonly locale: Locale }): ReactElement {
  const paused = useSession().data?.status === "paused";
  const pause = usePauseAccount();
  return (
    <section className={`${CARD} min-w-0 flex-[1_1_260px]`} data-testid="pause-card">
      <div className="flex flex-col gap-[10px]">
        <h2 className={`${H2} text-[18px]`}>{t(locale, "privacy", "privacy.pause.heading")}</h2>
        <p className="m-0 text-sm leading-[1.6] text-muted">
          {t(locale, "privacy", paused ? "privacy.pause.pausedBody" : "privacy.pause.body")}
        </p>
        <div className="flex flex-wrap items-center gap-3">
          {paused ? (
            <ResumeButton locale={locale} />
          ) : (
            <button
              type="button"
              className={PAGE_SECONDARY_BUTTON}
              aria-disabled={pause.isPending || undefined}
              onClick={() => {
                if (!pause.isPending) pause.mutate();
              }}
            >
              {t(locale, "privacy", "privacy.pause.button")}
            </button>
          )}
          {pause.isError && (
            <p role="alert" className="m-0 basis-full text-sm text-danger">
              {t(locale, "privacy", "privacy.pause.error")}
            </p>
          )}
        </div>
      </div>
    </section>
  );
}
