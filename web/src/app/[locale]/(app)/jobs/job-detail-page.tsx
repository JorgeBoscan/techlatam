"use client";

import { useSearchParams } from "next/navigation";
import type { ReactElement } from "react";
import { Suspense } from "react";

import { JobDetailView } from "@/components/app/job/job-detail-view";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

/**
 * Reads `?id=` from the URL (the routing decision below) and renders
 * `JobDetailView`. Split out only for the `Suspense` boundary
 * `useSearchParams` needs under static export — the same pattern
 * `use-today-list-state.ts` and `account-menu.tsx`'s `LocaleMenu`
 * already use.
 */
function JobDetailFromUrl({ locale }: { readonly locale: Locale }): ReactElement {
  const searchParams = useSearchParams();
  const id = searchParams.get("id") ?? undefined;
  return <JobDetailView jobId={id} locale={locale} />;
}

/**
 * The job detail route (T078, FR-036). Lives at `(app)/jobs?id=<uuid>`,
 * **not** `(app)/jobs/[id]` — the one unusual routing decision this WP
 * makes, written down here because the review guidance asks for it:
 *
 * `output: "export"` (`next.config.ts`) has no server at request time,
 * so a dynamic path segment can only ever serve the exact set of pages
 * `generateStaticParams` enumerated at build time (job ids are not
 * knowable then — "a static export cannot enumerate job ids"). A
 * `[id]` segment would need either (a) a CDN rewrite of every request
 * under any locale's `jobs` path to one placeholder file, which only the
 * AWS lane can configure (the same split WP08 records: "a static export
 * cannot return a real 404 status by itself; the status comes from the
 * CDN configuration") and does not exist yet in this mission, or (b) reading
 * the real id from `window.location` instead of Next's own `params`,
 * which is correct only once the CDN rewrite above is in place. Either
 * way this route would depend on infrastructure this WP cannot build or
 * verify.
 *
 * A query parameter carries no such dependency: `/en/jobs/index.html` is
 * one ordinary static file regardless of what follows `?id=`, so any
 * static host — the plain dev-mode export verified for this WP, and the
 * eventual CDN — serves it correctly with zero rewrite rules. The actual
 * id is read purely client-side, via `useSearchParams`, exactly like
 * Today's own tab/sort/filter state.
 */
export default function JobDetailPage({ locale }: { readonly locale: Locale }): ReactElement {
  return (
    <Suspense
      fallback={
        <div role="status" aria-live="polite" className="px-5 py-8 text-sm text-muted sm:px-6">
          {t(locale, "job", "detail.loading")}
        </div>
      }
    >
      <JobDetailFromUrl locale={locale} />
    </Suspense>
  );
}
