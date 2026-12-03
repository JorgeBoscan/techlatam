import type { ReactElement } from "react";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import type { ListErrorKind } from "../derive-list-state";

const PREFIX_BY_KIND: Record<ListErrorKind, "error.paused" | "error.notImplemented" | "error.generic"> = {
  paused: "error.paused",
  notImplemented: "error.notImplemented",
  generic: "error.generic",
};

/**
 * Review Guidance #2: an induced error must never render as an empty
 * state. This is the only branch that can follow a failed `/v1/jobs`
 * request, and it tells apart the kill switch (`503`, honest: "paused,
 * try again shortly") from a route not built yet in this environment
 * (`501`) from any other failure (retry) — T070: "the error state must
 * be honest about a 503 versus a 501 versus a generic failure."
 */
export function ListError({
  locale,
  kind,
  onRetry,
}: {
  readonly locale: Locale;
  readonly kind: ListErrorKind;
  readonly onRetry: () => void;
}): ReactElement {
  // eslint-disable-next-line security/detect-object-injection -- `kind` is the closed `ListErrorKind` union, never external input.
  const prefix = PREFIX_BY_KIND[kind];

  return (
    <div role="alert" className="flex flex-col items-start gap-2 rounded-[18px] border border-border bg-surface p-6">
      <h2 className="font-display text-lg font-semibold text-text">{t(locale, "today", `${prefix}.heading`)}</h2>
      <p className="text-sm text-muted">{t(locale, "today", `${prefix}.body`)}</p>
      {kind === "generic" && (
        <button
          type="button"
          onClick={onRetry}
          className="min-h-11 rounded-[8px] border border-border px-4 text-sm font-medium text-text"
        >
          {t(locale, "today", "error.generic.retry")}
        </button>
      )}
    </div>
  );
}
