"use client";

import { useQuery } from "@tanstack/react-query";
import { notFound } from "next/navigation";
import type { ReactElement } from "react";

import { t, tPlural } from "@/i18n/dictionaries";
import { formatDate, formatNumber } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";
import { apiClient, ApiError } from "@/lib/api-client";
import { useSession } from "@/lib/queries/me";
import type { components } from "@/types/api";

import { CARD, H1, H2, Row, Tile } from "../admin-card";
import { AdminFrame } from "../admin-frame";

type Reviews = components["schemas"]["AdminReviews"];

/** `GET /v1/admin/reviews`: aggregates and the newest comments, never an author. Read-only, so a failure is only retried by hand. */
function useAdminReviews(enabled: boolean) {
  return useQuery({
    queryKey: ["admin", "reviews"],
    queryFn: () => apiClient.request("/v1/admin/reviews", "get"),
    enabled,
    retry: false,
    staleTime: 0,
    gcTime: 0,
  });
}

function oneDecimal(locale: Locale, value: number): string {
  return formatNumber(locale, value, { minimumFractionDigits: 1, maximumFractionDigits: 1 });
}

/** AdminReviews.dc.html: Average, This month and With comments, three tiles in one row. */
function Tiles({ locale, data }: { readonly locale: Locale; readonly data: Reviews }): ReactElement {
  const outOf = (average: number) => t(locale, "admin", "reviews.outOf", { average: oneDecimal(locale, average) });
  return (
    <Row gap={3}>
      <Tile
        label={t(locale, "admin", "reviews.average")}
        value={outOf(data.all_time.average)}
        note={tPlural(locale, "admin", "reviews.count", data.all_time.count)}
      />
      <Tile
        label={t(locale, "admin", "reviews.thisMonth")}
        value={outOf(data.this_month.average)}
        note={tPlural(locale, "admin", "reviews.count", data.this_month.count)}
      />
      <Tile
        label={t(locale, "admin", "reviews.withComments")}
        value={t(locale, "admin", "reviews.percent", {
          value: formatNumber(locale, Math.round(data.with_comment_pct)),
        })}
        note=""
      />
    </Row>
  );
}

/** The Distribution card: 5 to 1 stars, a 12 px bar whose width is the share of the largest count, and the count. */
function Distribution({ locale, data }: { readonly locale: Locale; readonly data: Reviews }): ReactElement {
  const d = data.distribution;
  const bars = [
    [5, d["5"]],
    [4, d["4"]],
    [3, d["3"]],
    [2, d["2"]],
    [1, d["1"]],
  ] as const;
  const total = bars.reduce((sum, [, count]) => sum + count, 0);
  return (
    <div className={`${CARD} min-w-0 flex-[1_1_360px]`} data-testid="reviews-distribution">
      <div className="flex flex-col gap-2.5">
        <h2 className={H2}>{t(locale, "admin", "reviews.distribution")}</h2>
        {bars.map(([star, count]) => {
          return (
            <div key={star} className="flex items-center gap-3 text-[14px]">
              <span className="flex-[0_0_60px] text-text">{tPlural(locale, "admin", "reviews.stars", star)}</span>
              <div className="h-3 flex-[1_1_auto] rounded-[4px] bg-panel">
                <div
                  className="h-3 rounded-[4px] bg-accent"
                  style={{ width: `${total ? String(Math.round((count / total) * 100)) : "0"}%` }}
                />
              </div>
              <span className="flex-[0_0_40px] text-right text-muted">{formatNumber(locale, count)}</span>
            </div>
          );
        })}
      </div>
    </div>
  );
}

/** Latest comments: "N stars · date" and the text, as text only (never markup). Empty: one line in the card's own style. */
function Latest({ locale, data }: { readonly locale: Locale; readonly data: Reviews }): ReactElement {
  return (
    <div className={`${CARD} min-w-0 flex-[1_1_420px]`} data-testid="reviews-latest">
      <div className="flex flex-col">
        <h2 className={H2}>{t(locale, "admin", "reviews.latest")}</h2>
        {data.latest.length === 0 ? (
          <p className="m-0 pt-3 text-[14px] leading-[1.6] text-muted">
            {t(locale, "admin", data.all_time.count === 0 ? "reviews.empty" : "reviews.emptyComments")}
          </p>
        ) : (
          <ul className="m-0 p-0">
            {data.latest.map((review, index) => (
              <li key={index} className="flex list-none flex-col gap-1 border-b border-border py-3">
                <span className="text-[13px] text-muted">
                  {t(locale, "admin", "reviews.starsDate", {
                    stars: tPlural(locale, "admin", "reviews.stars", review.stars),
                    date: formatDate(locale, new Date(`${review.date}T00:00:00Z`), {
                      dateStyle: "medium",
                      timeZone: "UTC",
                    }),
                  })}
                </span>
                <p className="m-0 text-[14px] leading-[1.6] break-words text-text">{review.comment}</p>
              </li>
            ))}
          </ul>
        )}
      </div>
    </div>
  );
}

function LoadError({ locale, retry }: { readonly locale: Locale; readonly retry: () => void }): ReactElement {
  return (
    <div role="alert" className={`${CARD} flex flex-col items-start gap-3`}>
      <h2 className={H2}>{t(locale, "admin", "reviews.error.heading")}</h2>
      <p className="m-0 text-[14px] leading-[1.6] text-muted">{t(locale, "admin", "reviews.error.body")}</p>
      <button
        type="button"
        onClick={retry}
        className="min-h-11 cursor-pointer rounded-lg border border-border bg-surface px-3.5 text-[14px] font-semibold text-text"
      >
        {t(locale, "admin", "reviews.error.retry")}
      </button>
    </div>
  );
}

function Page({ locale }: { readonly locale: Locale }): ReactElement {
  const reviews = useAdminReviews(true);
  if (reviews.error instanceof ApiError && reviews.error.status === 403) notFound();
  let body: ReactElement;
  if (reviews.data) {
    body = (
      <>
        <Tiles locale={locale} data={reviews.data} />
        <div className="flex flex-wrap items-start gap-4">
          <Distribution locale={locale} data={reviews.data} />
          <Latest locale={locale} data={reviews.data} />
        </div>
      </>
    );
  } else if (reviews.isError) {
    body = <LoadError locale={locale} retry={() => void reviews.refetch()} />;
  } else {
    body = (
      <p role="status" className="m-0 text-[14px] text-muted">
        {t(locale, "admin", "reviews.loading")}
      </p>
    );
  }
  return (
    <AdminFrame locale={locale} current="reviews">
      <h1 className={H1}>{t(locale, "admin", "reviews.title")}</h1>
      {body}
    </AdminFrame>
  );
}

/** The admin Service reviews page (AdminReviews.dc.html). The page is a convenience, never the guard: the server answers a non-admin with 403. */
export function AdminReviews({ locale }: { readonly locale: Locale }): ReactElement | null {
  const session = useSession();
  if (session.isPending) return null;
  if (session.data?.role !== "admin") notFound();
  return <Page locale={locale} />;
}
