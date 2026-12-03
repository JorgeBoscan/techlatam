"use client";

import type { ReactElement } from "react";
import { Suspense } from "react";

import { MissingProfileNotice } from "@/components/app/forms/missing-profile-notice";
import { LoadingSkeleton } from "@/components/app/list/empty-states/loading-skeleton";
import { JobList } from "@/components/app/list/job-list";
import { useTodayListState } from "@/components/app/list/use-today-list-state";
import type { Locale } from "@/i18n/locales";

/**
 * Reads the active tab/sort/filters from `useTodayListState` (which
 * calls `useSearchParams`) and renders `JobList`. Split out from
 * `TodayView` only so the `Suspense` boundary below wraps exactly the
 * part that needs it — `account-menu.tsx`'s `LocaleMenu` comment
 * explains why a `Suspense` boundary is required here at all (Next's
 * static export).
 *
 * `missingProfileExplanation` is WP13's `MissingProfileNotice` (T068),
 * passed straight through into T070's named slot
 * (`profile-incomplete-slot.tsx`). `MissingProfileNotice` already
 * renders `null` once a profile exists, so passing it unconditionally
 * is safe — `derive-list-state.ts`'s precedence (rule 5) is still what
 * decides whether the slot is ever reached at all; a populated list
 * never renders this. Review cycle 6: this prop was going through as
 * `undefined` at this exact call site, so the slot never received
 * anything even in the empty+incomplete-profile case. See
 * `today-view.test.tsx` for the regression test.
 */
function TodayListFromUrl({ locale }: { readonly locale: Locale }): ReactElement {
  const listState = useTodayListState();
  return (
    <JobList
      locale={locale}
      listState={listState}
      missingProfileExplanation={<MissingProfileNotice locale={locale} />}
    />
  );
}

/**
 * The Today page's client half (T070). A loading skeleton — not
 * `null` — is the right `Suspense` fallback here: unlike the account
 * menu's closed-by-default `LocaleMenu`, this is the page's entire
 * visible content on first paint.
 */
export function TodayView({ locale }: { readonly locale: Locale }): ReactElement {
  return (
    <Suspense fallback={<LoadingSkeleton />}>
      <TodayListFromUrl locale={locale} />
    </Suspense>
  );
}
