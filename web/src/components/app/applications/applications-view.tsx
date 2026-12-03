"use client";

import type { ReactElement } from "react";
import { Suspense } from "react";

import { LoadingSkeleton } from "@/components/app/list/empty-states/loading-skeleton";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import type { ApplicationsResult } from "@/lib/queries/applications";
import { useApplications } from "@/lib/queries/applications";

import { ApplicationsEmptyState } from "./applications-empty-state";
import { ApplicationsError } from "./applications-error";
import { ApplicationsToolbar } from "./applications-toolbar";
import { ApplicationBoard } from "./board/application-board";
import { ApplicationList } from "./list/application-list";
import type { ApplicationsViewApi } from "./use-applications-view";
import { useApplicationsView } from "./use-applications-view";

/**
 * The body below the toolbar (T084's two empty states, plus the board/
 * list switch) — pulled out of `ApplicationsFromUrl`'s JSX so the
 * decision is a sequence of early returns rather than a nested ternary
 * (`sonarjs/no-nested-conditional`), which reads the same but lints
 * cleaner than three stacked `? :`.
 */
function ApplicationsBody({
  locale,
  view,
  base,
  filtered,
}: {
  readonly locale: Locale;
  readonly view: ApplicationsViewApi;
  readonly base: ApplicationsResult;
  readonly filtered: ApplicationsResult;
}): ReactElement {
  if (base.error) {
    return <ApplicationsError locale={locale} />;
  }
  if (base.applications.length === 0) {
    return <ApplicationsEmptyState locale={locale} variant="none" />;
  }
  if (filtered.applications.length === 0) {
    return <ApplicationsEmptyState locale={locale} variant="noMatches" />;
  }
  if (view.effectiveView === "board") {
    return <ApplicationBoard applications={filtered.applications} locale={locale} />;
  }
  return <ApplicationList applications={filtered.applications} locale={locale} />;
}

/**
 * Reads the active view/search/Show-closed from the URL
 * (`useApplicationsView`, which calls `useSearchParams`) and renders
 * the page — split out from `ApplicationsView` only so the `Suspense`
 * boundary below wraps exactly the part that needs it, the same reason
 * `today-view.tsx`'s `TodayListFromUrl` is split out.
 *
 * Two `useApplications` calls, not one: `base` (Show closed only) is
 * what tells "no applications yet" apart from "a search with no
 * matches" (T084); `filtered` (Show closed AND the search query) is
 * what the board/list actually render. Both share the same underlying
 * fetch (`keys.applications.list()`'s key never varies by filters — see
 * that hook's own comment), so this is not a second network request.
 */
function ApplicationsFromUrl({ locale }: { readonly locale: Locale }): ReactElement {
  const view = useApplicationsView();
  const base = useApplications({ showClosed: view.state.showClosed });
  const filtered = useApplications({ showClosed: view.state.showClosed, q: view.state.q });

  if (view.isDesktop === undefined || base.isLoading) {
    return <LoadingSkeleton />;
  }

  return (
    <div className="flex flex-col gap-6">
      <h1 className="font-display text-2xl font-bold text-text">{t(locale, "applications", "heading")}</h1>
      <ApplicationsToolbar
        locale={locale}
        state={view.state}
        isDesktop={view.isDesktop}
        onQueryChange={view.setQuery}
        onShowClosedChange={view.setShowClosed}
        onViewChange={view.setView}
      />
      <ApplicationsBody locale={locale} view={view} base={base} filtered={filtered} />
    </div>
  );
}

/** My applications (F9, FR-038/FR-039). See `ApplicationsFromUrl` for why this only wraps a `Suspense` boundary. */
export function ApplicationsView({ locale }: { readonly locale: Locale }): ReactElement {
  return (
    <Suspense fallback={<LoadingSkeleton />}>
      <ApplicationsFromUrl locale={locale} />
    </Suspense>
  );
}
