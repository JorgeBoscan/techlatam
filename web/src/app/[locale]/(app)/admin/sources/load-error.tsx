import type { ReactElement } from "react";

import { PAGE_SECONDARY_BUTTON } from "@/components/ui/button-classes";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import { CARD, H2 } from "../admin-card";

/** A card that could not load: its heading, "Try again in a moment." and the Retry button (shared by both lists of the page). */
export function LoadError({
  locale,
  heading,
  retry,
}: {
  readonly locale: Locale;
  readonly heading: string;
  readonly retry: () => void;
}): ReactElement {
  return (
    <div role="alert" className={`${CARD} flex flex-col items-start gap-3`}>
      <h2 className={H2}>{heading}</h2>
      <p className="m-0 text-[14px] leading-[1.6] text-muted">{t(locale, "admin", "sources.loadError.body")}</p>
      <button type="button" onClick={retry} className={PAGE_SECONDARY_BUTTON}>
        {t(locale, "admin", "sources.loadError.retry")}
      </button>
    </div>
  );
}
