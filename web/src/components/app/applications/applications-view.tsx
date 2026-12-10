"use client";

import type { ReactElement } from "react";
import { Suspense } from "react";

import { LoadingSkeleton } from "@/components/app/list/empty-states/loading-skeleton";
import { useProfileRedirect } from "@/components/app/onboarding-redirect";
import type { Locale } from "@/i18n/locales";
import type { ApplicationsResult } from "@/lib/queries/applications";
import { useApplications } from "@/lib/queries/applications";
import { useSession } from "@/lib/queries/me";

import { ApplicationsEmptyState } from "./applications-empty-state";
import { ApplicationsError } from "./applications-error";
import { ApplicationsHeader } from "./applications-header";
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

  // Without a complete profile the page is on its way to onboarding: the loading state, never an error.
  const redirecting = useProfileRedirect(locale, base.error);
  // Wait for the session too, as the job list does, so an incomplete account never flashes the empty state first.
  const session = useSession();

  if (view.isDesktop === undefined || base.isLoading || session.isLoading || redirecting) {
    return <LoadingSkeleton />;
  }

  return (
    <div className="flex flex-col gap-5">
      <ApplicationsHeader locale={locale} view={view.state.view} onViewChange={view.setView} />
      <ApplicationsToolbar
        locale={locale}
        state={view.state}
        onQueryChange={view.setQuery}
        onShowClosedChange={view.setShowClosed}
      />
      <ApplicationsBody locale={locale} view={view} base={base} filtered={filtered} />
    </div>
  );
}

/**
 * My applications (F9, FR-038/FR-039). See `ApplicationsFromUrl` for why this wraps a `Suspense` boundary. The page
 * supplies its own container, as the design's `<main>` does (1200 px, 32 / 24 px padding; 24 / 16 px at 640 px and below)
 * (the page's line height is the site's `normal`, set in globals.css; a style names one only where the design does:
 * the h1 1.1, the description 1.6).
 */
export function ApplicationsView({ locale }: { readonly locale: Locale }): ReactElement {
  return (
    <div className="mx-auto w-full max-w-[1200px] px-4 py-6 min-[641px]:px-6 min-[641px]:py-8">
      <Suspense fallback={<LoadingSkeleton />}>
        <ApplicationsFromUrl locale={locale} />
      </Suspense>
    </div>
  );
}
