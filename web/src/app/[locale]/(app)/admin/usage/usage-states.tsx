import type { ReactElement } from "react";

import { PAGE_PRIMARY_BUTTON } from "@/components/ui/button-classes";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import { H2 } from "../admin-card";
import styles from "./usage.module.css";
import { NOTE } from "./usage-parts";

/** The page's three states besides the figures (AdminUsage.dc.html): loading, error, and "no previous period". */
const SKELETON_CARD = "box-border min-w-0 rounded-[18px] border border-border bg-surface p-4 min-[641px]:p-6";

function SkeletonCard({ grow, block }: { readonly grow: string; readonly block: number }): ReactElement {
  return (
    <div className={`${SKELETON_CARD} ${grow} ${styles["skeleton"] ?? ""}`}>
      <div className="flex flex-col gap-3">
        <div className="h-3 w-[40%] rounded-md bg-panel" />
        <div className="h-7 w-[60%] rounded-md bg-panel" />
        <div className="rounded-[10px] bg-panel" style={{ height: block }} />
      </div>
    </div>
  );
}

/** Three rows of skeleton cards, with "Loading figures…" (a polite status) above them. */
export function Loading({ locale }: { readonly locale: Locale }): ReactElement {
  return (
    <div aria-busy="true" data-testid="usage-loading" className="flex flex-col gap-4">
      <p role="status" className={NOTE}>
        {t(locale, "admin", "usage.loading")}
      </p>
      <div className="flex flex-wrap gap-3">
        {[0, 1, 2].map((i) => (
          <SkeletonCard key={i} grow="flex-[1_1_200px]" block={0} />
        ))}
      </div>
      <div className="flex flex-wrap gap-4">
        <SkeletonCard grow="flex-[2_1_480px]" block={140} />
        <SkeletonCard grow="flex-[1_1_280px]" block={140} />
      </div>
      <div className="flex flex-wrap gap-4">
        <SkeletonCard grow="flex-[1_1_380px]" block={80} />
        <SkeletonCard grow="flex-[1_1_380px]" block={80} />
      </div>
    </div>
  );
}

/** The request failed: its error code, and "Try again", which asks again (nothing retries by itself). */
export function LoadFailed({
  locale,
  code,
  retry,
}: {
  readonly locale: Locale;
  readonly code: string;
  readonly retry: () => void;
}): ReactElement {
  return (
    <div className="box-border min-w-0 rounded-[18px] border border-border bg-surface p-4 min-[641px]:p-8">
      <div role="alert" className="flex flex-col items-start gap-3">
        <span
          aria-hidden="true"
          className="flex h-11 w-11 items-center justify-center rounded-full bg-danger-soft text-danger"
        >
          <svg
            width="22"
            height="22"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            strokeWidth="2.2"
            strokeLinecap="round"
            strokeLinejoin="round"
          >
            <path d="M12 3l10 18H2z" />
            <path d="M12 10v5M12 18h.01" />
          </svg>
        </span>
        <h2 className={H2}>{t(locale, "admin", "usage.error.heading")}</h2>
        <p className={NOTE}>{t(locale, "admin", "usage.error.body", { code })}</p>
        <button type="button" className={PAGE_PRIMARY_BUTTON} onClick={retry}>
          {t(locale, "admin", "usage.error.retry")}
        </button>
      </div>
    </div>
  );
}

/** A new service: no previous period yet, so every change reads "—". */
export function NoPreviousNote({ locale }: { readonly locale: Locale }): ReactElement {
  return (
    <div
      role="note"
      className="rounded-[14px] border border-dashed border-border px-4 py-3 text-[14px] leading-[1.6] text-muted"
    >
      {t(locale, "admin", "usage.emptyNote")}
    </div>
  );
}
