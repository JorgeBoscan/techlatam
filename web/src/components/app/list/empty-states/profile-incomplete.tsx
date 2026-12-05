import type { ReactElement } from "react";

import { firstUnfinishedStep, stepPath } from "@/components/app/forms/onboarding-steps";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { localePath } from "@/i18n/locales";
import { useSession } from "@/lib/queries/me";

import { actionClass, EmptyCard } from "./empty-card";

/**
 * TodayEmpty.dc.html "State: no profile yet": "Set up profile" (onboarding) and "Connect your AI". "Set up profile"
 * resumes at the first step the account has not done (step 2 when only the preferences are missing).
 */
export function ProfileIncomplete({ locale }: { readonly locale: Locale }): ReactElement {
  const onboarding = useSession().data?.onboarding;
  const step = (onboarding && firstUnfinishedStep(onboarding)) ?? "profile";
  return (
    <div data-testid="profile-incomplete-slot">
      <EmptyCard
        title={t(locale, "today", "empty.noProfile.heading")}
        body={t(locale, "today", "empty.noProfile.body")}
        actions={
          <>
            <a href={stepPath(locale, step)} className={actionClass(true)}>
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
