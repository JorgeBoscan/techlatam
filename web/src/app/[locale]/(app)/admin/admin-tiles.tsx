import type { ReactElement, ReactNode } from "react";

import { t, tPlural } from "@/i18n/dictionaries";
import { formatNumber } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";
import type { AdminMetrics } from "@/lib/queries/admin";

import { CARD, Row, Tile } from "./admin-card";
import { findHiddenK } from "./usage/usage-model";
import { CellValue, HiddenLegend } from "./usage/usage-parts";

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

const WEB = "\u0000web";
const MCP = "\u0000mcp";

/**
 * The Weekly active tile. The three counts are people, so each can be hidden (fewer than k): the Usage page's
 * "fewer than k" chip stands in the number's place, in the headline and in the "web · MCP" line. Same markup as `Tile`
 * (its value and note are text only, so this one is drawn here).
 */
function WeeklyTile({
  locale,
  weekly,
}: {
  readonly locale: Locale;
  readonly weekly: AdminMetrics["weekly_active"];
}): ReactElement {
  // "· MCP N" stays on one line, so the dot is never left at the end of one.
  const note: ReactNode[] = t(locale, "admin", "weeklyNote", { web: WEB, mcp: MCP })
    .split(new RegExp(`(${WEB}|${MCP})`))
    .reduce<ReactNode[]>((nodes, part, i) => {
      if (part === WEB) return [...nodes, <CellValue key={i} locale={locale} cell={weekly.web} />];
      if (part !== MCP) return [...nodes, part];
      const dot = nodes.pop();
      return [
        ...nodes,
        <span key={i} className="whitespace-nowrap">
          {dot}
          <CellValue locale={locale} cell={weekly.mcp} />
        </span>,
      ];
    }, []);
  return (
    <div data-tile className={`${CARD} min-w-0 flex-[1_1_200px]`}>
      <div className="flex flex-col gap-1.5">
        <span className="text-[12px] leading-[15px] font-bold tracking-[0.08em] text-accent-text uppercase">
          {t(locale, "admin", "tiles.weekly")}
        </span>
        <span data-testid="tile-value" className="font-display text-[28px] leading-[36px] font-bold text-text">
          <CellValue locale={locale} cell={weekly.total} />
        </span>
        <p className="m-0 text-[13px] leading-[1.6] text-muted">{note}</p>
      </div>
    </div>
  );
}

/** The first row of the render: AWS spend, AI budget, Active users, Weekly active. */
export function TopTiles({ locale, data }: { readonly locale: Locale; readonly data: AdminMetrics }): ReactElement {
  const k = findHiddenK(data.weekly_active);
  return (
    <>
      <Row gap={3}>
        {awsTile(locale, data.aws_spend)}
        <Tile
          label={t(locale, "admin", "tiles.ai")}
          value={money(locale, data.ai_budget.spent_usd, 2)}
          note={t(locale, "admin", "aiNote", { budget: formatNumber(locale, data.ai_budget.budget_usd) })}
        />
        {usersTile(locale, data.users)}
        <WeeklyTile locale={locale} weekly={data.weekly_active} />
      </Row>
      {k !== undefined && <HiddenLegend locale={locale} k={k} />}
    </>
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
