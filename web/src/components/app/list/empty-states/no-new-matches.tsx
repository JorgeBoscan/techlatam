import type { ReactElement } from "react";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { localePath } from "@/i18n/locales";

import { actionClass, EmptyCard } from "./empty-card";

/** TodayEmpty.dc.html "State: no new matches today": three hints, "Edit preferences" and "See all matches". */
export function NoNewMatches({
  locale,
  onSeeAll,
}: {
  readonly locale: Locale;
  readonly onSeeAll: () => void;
}): ReactElement {
  return (
    <EmptyCard
      title={t(locale, "today", "empty.noNew.heading")}
      body={t(locale, "today", "empty.noNew.body")}
      actions={
        <>
          <a href={`${localePath(locale)}/profile`} className={actionClass(true)}>
            {t(locale, "today", "empty.noNew.editPreferences")}
          </a>
          <button type="button" onClick={onSeeAll} className={actionClass(false)}>
            {t(locale, "today", "empty.noNew.seeAll")}
          </button>
        </>
      }
    >
      <ul className="m-0 list-disc pl-5 text-sm leading-[1.7] text-text">
        <li>{t(locale, "today", "empty.noNew.hintCity")}</li>
        <li>{t(locale, "today", "empty.noNew.hintContractor")}</li>
        <li>{t(locale, "today", "empty.noNew.hintSalary")}</li>
      </ul>
    </EmptyCard>
  );
}
