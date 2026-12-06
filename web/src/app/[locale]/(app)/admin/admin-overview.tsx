"use client";

import { notFound } from "next/navigation";
import type { ReactElement, ReactNode } from "react";

import { t } from "@/i18n/dictionaries";
import { formatNumber } from "@/i18n/format";
import { type Locale, localePath } from "@/i18n/locales";
import { ApiError } from "@/lib/api-client";
import { type AdminMetrics, useAdminMetrics } from "@/lib/queries/admin";
import { useSession } from "@/lib/queries/me";

import { CARD } from "./admin-card";
import { CostChart, UsageChart } from "./admin-charts";
import { SourcesCard } from "./admin-sources";
import { BottomTiles, TopTiles } from "./admin-tiles";

/** Admin.dc.html `h1.tl-h1`: Space Grotesk 700, 32 px (30 on a phone), line height 1.1, -0.02em. */
const H1 = "m-0 font-display text-[30px] leading-[1.1] font-bold tracking-[-0.02em] text-text min-[641px]:text-[32px]";
const PILL = "inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 text-[12px] font-semibold";

/**
 * The page column (Admin.dc.html `main.tl-main`): 1200 px, padding 32 / 24 (24 / 16 on a phone), the admin menu on
 * the left (stacked above the page on a phone) and the overview in a 20 px column. Only the pages that exist are
 * linked: the design's other six admin pages are not built yet.
 */
function Frame({ locale, children }: { readonly locale: Locale; readonly children: ReactNode }): ReactElement {
  return (
    <div className="mx-auto box-border w-full max-w-[1200px] px-4 py-6 min-[641px]:px-6 min-[641px]:py-8">
      <div className="flex flex-wrap items-start gap-8">
        <nav
          aria-label={t(locale, "admin", "navLabel")}
          className="flex max-w-[240px] flex-[1_1_200px] flex-col gap-0.5"
        >
          <div className="px-2.5 pb-2">
            <span className="text-[12px] font-bold tracking-[0.08em] text-accent-text uppercase">
              {t(locale, "admin", "navLabel")}
            </span>
          </div>
          <a
            href={`${localePath(locale)}/admin`}
            aria-current="page"
            className="flex min-h-11 items-center rounded-md bg-panel px-2.5 text-[14px] text-text no-underline"
          >
            {t(locale, "admin", "navOverview")}
          </a>
        </nav>
        <div className="flex min-w-0 flex-[999_1_560px] flex-col gap-5">{children}</div>
      </div>
    </div>
  );
}

function Heading({ locale, data }: { readonly locale: Locale; readonly data?: AdminMetrics }): ReactElement {
  return (
    <div className="flex flex-wrap items-end justify-between gap-3">
      <h1 className={H1}>{t(locale, "admin", "title")}</h1>
      {data && (
        <span
          className={`${PILL} ${data.status === "paused" ? "bg-warning-soft text-warning" : "bg-accent-soft text-accent-text"}`}
        >
          {t(locale, "admin", "status.line", {
            status: t(locale, "admin", data.status === "paused" ? "status.paused" : "status.running"),
            ceiling: formatNumber(locale, data.aws_spend.ceiling_usd),
          })}
        </span>
      )}
    </div>
  );
}

function LoadError({ locale, retry }: { readonly locale: Locale; readonly retry: () => void }): ReactElement {
  return (
    <div role="alert" className={`${CARD} flex flex-col items-start gap-3`}>
      <h2 className="m-0 font-display text-[18px] leading-[1.2] font-bold text-text">
        {t(locale, "admin", "error.heading")}
      </h2>
      <p className="m-0 text-[14px] leading-[1.6] text-muted">{t(locale, "admin", "error.body")}</p>
      <button
        type="button"
        onClick={retry}
        className="min-h-11 rounded-xl border border-border bg-surface px-5 text-[15px] font-semibold text-text"
      >
        {t(locale, "admin", "error.retry")}
      </button>
    </div>
  );
}

/**
 * The Admin overview (FR-011, `docs/design/pages/Admin.dc.html`). The page is a convenience, never the guard: the
 * server answers a user session and every personal token with 403, and a 403 here shows the not-found page. A
 * user session never even asks.
 */
export function AdminOverview({ locale }: { readonly locale: Locale }): ReactElement | null {
  const session = useSession();
  const isAdmin = session.data?.role === "admin";
  const metrics = useAdminMetrics(isAdmin);

  if (session.isPending) return null;
  if (session.data && !isAdmin) notFound();
  if (metrics.error instanceof ApiError && metrics.error.status === 403) notFound();

  let body: ReactNode;
  if (metrics.data) {
    body = (
      <>
        <Heading locale={locale} data={metrics.data} />
        <TopTiles locale={locale} data={metrics.data} />
        <div className="flex flex-wrap gap-4">
          <CostChart locale={locale} data={metrics.data} />
          <UsageChart locale={locale} data={metrics.data} />
        </div>
        <SourcesCard locale={locale} data={metrics.data} />
        <BottomTiles locale={locale} data={metrics.data} />
      </>
    );
  } else if (metrics.isError) {
    body = (
      <>
        <Heading locale={locale} />
        <LoadError locale={locale} retry={() => void metrics.refetch()} />
      </>
    );
  } else {
    body = (
      <>
        <Heading locale={locale} />
        <p role="status" className="m-0 text-[14px] text-muted">
          {t(locale, "admin", "loading")}
        </p>
      </>
    );
  }
  return <Frame locale={locale}>{body}</Frame>;
}
