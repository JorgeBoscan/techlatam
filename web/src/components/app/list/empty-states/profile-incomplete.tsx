import type { ReactElement } from "react";

import { stepPath } from "@/components/app/forms/onboarding-steps";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { localePath } from "@/i18n/locales";

import { actionClass, EmptyCard } from "./empty-card";

/**
 * TodayEmpty.dc.html "State: no profile yet": "Set up profile" (onboarding) and "Connect your AI". "Set up profile"
 * goes to step 1; its resume rule forwards to step 2 when only those fields are missing. Today now sends an
 * incomplete profile to onboarding itself (useProfileRedirect, FR-012), so this card is a fallback only.
 */
export function ProfileIncomplete({ locale }: { readonly locale: Locale }): ReactElement {
  return (
    <div data-testid="profile-incomplete-slot">
      <EmptyCard
        title={t(locale, "today", "empty.noProfile.heading")}
        body={t(locale, "today", "empty.noProfile.body")}
        actions={
          <>
            <a href={stepPath(locale, "profile")} className={actionClass(true)}>
              {t(locale, "today", "empty.noProfile.setUp")}
            </a>
            <a href={`${localePath(locale)}/connect`} className={actionClass(false)}>
              {t(locale, "today", "empty.noProfile.connectAi")}
            </a>
          </>
        }
      />
    </div>
  );
}
