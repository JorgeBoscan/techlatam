import type { ReactElement } from "react";

import { t, tPlural } from "@/i18n/dictionaries";
import { formatNumber } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";
import type { AdminMetrics } from "@/lib/queries/admin";

import { Row, Tile } from "./admin-card";

export function money(locale: Locale, amount: number, fraction: number): string {
  const value = formatNumber(locale, amount, { minimumFractionDigits: fraction, maximumFractionDigits: 2 });
  return t(locale, "admin", "money", { amount: value });
}

function awsTile(locale: Locale, aws: AdminMetrics["aws_spend"]): ReactElement {
  const params = { ceiling: formatNumber(locale, aws.ceiling_usd), alert: formatNumber(locale, aws.alert_usd) };
  const label = t(locale, "admin", "tiles.aws");
  // A null month total is "the spend source is unavailable", never US$0: no figure is shown for it.
  const month = aws.month_usd ?? null;
  if (month === null) {
    return <Tile label={label} value="—" note={t(locale, "admin", "aws.unavailableNote", params)} />;
  }
  return <Tile label={label} value={money(locale, month, 2)} note={t(locale, "admin", "aws.note", params)} />;
}

function usersTile(locale: Locale, users: AdminMetrics["users"]): ReactElement {
  const waitlist = formatNumber(locale, users.waitlist);
  const cap = users.cap ?? null;
  const note =
    cap === null
      ? t(locale, "admin", "usersNoCap", { waitlist })
      : t(locale, "admin", "usersNote", { cap: formatNumber(locale, cap), waitlist });
  return <Tile label={t(locale, "admin", "tiles.users")} value={formatNumber(locale, users.active)} note={note} />;
}

/** The first row of the render: AWS spend, AI budget, Active users, Weekly active. */
export function TopTiles({ locale, data }: { readonly locale: Locale; readonly data: AdminMetrics }): ReactElement {
  const weekly = data.weekly_active;
  return (
    <Row gap={3}>
      {awsTile(locale, data.aws_spend)}
      <Tile
        label={t(locale, "admin", "tiles.ai")}
        value={money(locale, data.ai_budget.spent_usd, 2)}
        note={t(locale, "admin", "aiNote", { budget: formatNumber(locale, data.ai_budget.budget_usd) })}
      />
      {usersTile(locale, data.users)}
      <Tile
        label={t(locale, "admin", "tiles.weekly")}
        value={formatNumber(locale, weekly.total)}
        note={t(locale, "admin", "weeklyNote", {
          web: formatNumber(locale, weekly.web),
          mcp: formatNumber(locale, weekly.mcp),
        })}
      />
    </Row>
  );
}

/** The last row of the render: Parse unknowns, Unresolved locations, Open job reports, Service rating. */
export function BottomTiles({ locale, data }: { readonly locale: Locale; readonly data: AdminMetrics }): ReactElement {
  const { job_reports: reports, service_rating: rating } = data;
  const oldest = reports.oldest_days ?? null;
  return (
    <Row gap={4}>
      <Tile
        label={t(locale, "admin", "tiles.parse")}
        value={`${formatNumber(locale, data.parse_unknown_pct, { maximumFractionDigits: 1 })}%`}
        note={t(locale, "admin", "parseNote")}
      />
      <Tile
        label={t(locale, "admin", "tiles.locations")}
        value={formatNumber(locale, data.review_queue)}
        note={t(locale, "admin", "locationsNote")}
      />
      <Tile
        label={t(locale, "admin", "tiles.reports")}
        value={formatNumber(locale, reports.open)}
        note={oldest === null ? t(locale, "admin", "reportsNone") : tPlural(locale, "admin", "reportsOldest", oldest)}
      />
      <Tile
        label={t(locale, "admin", "tiles.rating")}
        value={
          rating.average === null || rating.average === undefined
            ? t(locale, "admin", "ratingNone")
            : t(locale, "admin", "ratingValue", {
                average: formatNumber(locale, rating.average, { maximumFractionDigits: 1 }),
              })
        }
        note={tPlural(locale, "admin", "ratingNote", rating.reviews)}
      />
    </Row>
  );
}
