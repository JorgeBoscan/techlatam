import type { ReactElement } from "react";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

/** "Copy it now. This is the only time you'll see this token" (TokenShown.dc.html's warning, `warning-soft` note). */
export function TokenOnceWarning({ locale, id }: { readonly locale: Locale; readonly id: string }): ReactElement {
  return (
    <div
      id={id}
      role="note"
      data-testid="token-once-warning"
      className="flex items-start gap-2.5 rounded-[10px] bg-warning-soft px-3.5 py-3 text-[14px] leading-normal text-text"
    >
      <strong className="flex-none">{t(locale, "connect", "create.onceStrong")}</strong>
      <span>{t(locale, "connect", "create.onceWarning")}</span>
    </div>
  );
}
