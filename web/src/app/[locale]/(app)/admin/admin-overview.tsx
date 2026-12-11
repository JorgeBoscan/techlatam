"use client";

import { notFound } from "next/navigation";
import type { ReactElement, ReactNode } from "react";

import { t } from "@/i18n/dictionaries";
import { formatNumber } from "@/i18n/format";
import { type Locale, localePath } from "@/i18n/locales";
import { ApiError } from "@/lib/api-client";
import { type AdminMetrics, useAdminMetrics } from "@/lib/queries/admin";
import { useSession } from "@/lib/queries/me";

import { CARD, H1 } from "./admin-card";
import { CostChart, UsageChart } from "./admin-charts";
import { AdminFrame } from "./admin-frame";
import { SourcesCard } from "./admin-sources";
import { BottomTiles, TopTiles } from "./admin-tiles";

const PILL = "inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 text-[12px] font-semibold";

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

/**
 * The sign-up burst warning: more accounts today (UTC) than the `admin.signup_burst_per_day` setting, 0 meaning off. It
 * uses the overview's warning look (the status pill's `warning-soft` fill and `warning` text) as a block with a link to
 * the accounts created today. The render draws no such notice, so it is built from the same tokens.
 */
export function signupBurst(data: AdminMetrics): boolean {
  return data.signup_burst_threshold > 0 && data.signups_today > data.signup_burst_threshold;
}

function BurstNotice({ locale, data }: { readonly locale: Locale; readonly data: AdminMetrics }): ReactElement {
  return (
    <div
      role="status"
      data-testid="signup-burst"
      className="flex flex-wrap items-center gap-x-4 gap-y-1 rounded-xl bg-warning-soft px-4 py-3 text-[14px] leading-[1.6] text-warning"
    >
      <span className="font-semibold">
        {t(locale, "admin", "burst.warning", {
          count: formatNumber(locale, data.signups_today),
          threshold: formatNumber(locale, data.signup_burst_threshold),
        })}
      </span>
      <a
        href={`${localePath(locale)}/admin/users?created=today`}
        className="relative font-semibold text-warning underline after:absolute after:-inset-y-3 after:inset-x-0 after:content-['']"
      >
        {t(locale, "admin", "burst.link")}
      </a>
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
        {signupBurst(metrics.data) && <BurstNotice locale={locale} data={metrics.data} />}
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
  return (
    <AdminFrame locale={locale} current="overview">
      {body}
    </AdminFrame>
  );
}
