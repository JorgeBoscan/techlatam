import type { ReactElement } from "react";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { localePath } from "@/i18n/locales";

/**
 * The detail route's non-happy-path states (T078: 404, an invalid id,
 * and a generic load failure) — a real heading and body plus a route
 * back, never a blank page. `role="alert"` (not `"status"`): all three
 * are failures the user did not expect, same as `ListError`
 * (`components/app/list/empty-states/list-error.tsx`).
 */
export function JobDetailMessage({
  locale,
  heading,
  body,
  onRetry,
}: {
  readonly locale: Locale;
  readonly heading: string;
  readonly body: string;
  readonly onRetry?: () => void;
}): ReactElement {
  return (
    <div role="alert" className="mx-auto flex max-w-[1200px] flex-col items-start gap-3 px-5 py-8 sm:px-6">
      <h1 className="font-display text-xl font-semibold text-text">{heading}</h1>
      <p className="text-sm text-muted">{body}</p>
      <div className="flex flex-wrap gap-3">
        {onRetry && (
          <button
            type="button"
            onClick={onRetry}
            className="min-h-11 rounded-[8px] border border-border px-4 text-sm font-medium text-text"
          >
            {t(locale, "job", "detail.retry")}
          </button>
        )}
        <a href={`${localePath(locale)}/today`} className="min-h-11 py-2.5 text-sm font-medium text-accent-text">
          {t(locale, "job", "detail.backLink")}
        </a>
      </div>
    </div>
  );
}
