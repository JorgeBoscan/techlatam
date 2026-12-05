import type { ReactElement } from "react";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import type { ListErrorKind } from "../derive-list-state";
import { actionClass, EmptyCard } from "./empty-card";

const PREFIX_BY_KIND: Record<ListErrorKind, "error.paused" | "error.notImplemented" | "error.generic"> = {
  paused: "error.paused",
  notImplemented: "error.notImplemented",
  generic: "error.generic",
};

/**
 * An induced error must never render as an empty state. This is the only branch that can follow a failed
 * `/v1/jobs` request, and it tells the kill switch (`503`, "paused, try again shortly") from a route not built yet
 * (`501`) from any other failure (retry). No render draws it, so it is the same card as the designed states.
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
    <EmptyCard
      role="alert"
      title={t(locale, "today", `${prefix}.heading`)}
      body={t(locale, "today", `${prefix}.body`)}
      actions={
        kind === "generic" ? (
          <button type="button" onClick={onRetry} className={actionClass(false)}>
            {t(locale, "today", "error.generic.retry")}
          </button>
        ) : undefined
      }
    />
  );
}
