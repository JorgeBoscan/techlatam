import type { ReactElement } from "react";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { localePath } from "@/i18n/locales";

import { actionClass, EmptyCard } from "./empty-card";

/** All matches (or a filtered tab) with nothing behind it: the source set itself is empty. */
export function NoJobsAtAll({ locale }: { readonly locale: Locale }): ReactElement {
  return (
    <EmptyCard
      title={t(locale, "today", "empty.noJobsAtAll.heading")}
      body={t(locale, "today", "empty.noJobsAtAll.body")}
      actions={
        <a href={`${localePath(locale)}/connect`} className={actionClass(false)}>
          {t(locale, "today", "empty.noJobsAtAll.connectAi")}
        </a>
      }
    />
  );
}
