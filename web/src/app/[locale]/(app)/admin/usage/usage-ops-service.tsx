import type { ReactElement, ReactNode } from "react";

import { t } from "@/i18n/dictionaries";
import { formatNumber } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";

import { DayBars } from "./usage-charts";
import { percent } from "./usage-format";
import {
  addPoints,
  type Cell,
  pointsChange,
  type Series,
  seriesPrevious,
  seriesTotal,
  shown,
  type UsageOperations,
} from "./usage-model";
import { Big, BigCell, ChangeChip, Eyebrow, Meter, NOTE, SectionTitle, UsageCard } from "./usage-parts";

/** "Service" (AdminUsage.dc.html): per day over the chosen range. */
interface Props {
  readonly locale: Locale;
  readonly data: UsageOperations;
  readonly days: number;
}

const total = (s: Series): Cell | null => seriesTotal(s);

/** A series' total as a number or an em dash. */
function totalText(locale: Locale, s: Series): string {
  const n = shown(total(s));
  return n === null ? "—" : formatNumber(locale, n);
}

function JobsCard({ locale, data, days }: Props): ReactElement {
  const label = t(locale, "admin", "usage.ops.service.closedLabel");
  return (
    <UsageCard grow="flex-[1_1_200px]">
      <Eyebrow>{t(locale, "admin", "usage.ops.service.jobs")}</Eyebrow>
      <div className="flex flex-wrap items-baseline gap-2">
        <Big>{totalText(locale, data.jobs_open)}</Big>
        <ChangeChip locale={locale} change={data.jobs_open.change} />
      </div>
      <p className={NOTE}>
        {t(locale, "admin", "usage.ops.service.closed", { count: totalText(locale, data.jobs_closed) })}
      </p>
      <DayBars locale={locale} label={label} points={data.jobs_closed.points} days={days} height={80} />
    </UsageCard>
  );
}

function UnknownCard({ locale, data, days }: Props): ReactElement {
  const s = data.unknown_term_pct;
  const now = shown(total(s));
  const label = t(locale, "admin", "usage.ops.service.unknownLabel");
  const one = (v: number): string => percent(locale, v, 1);
  return (
    <UsageCard grow="flex-[1_1_200px]">
      <Eyebrow>{t(locale, "admin", "usage.ops.service.unknown")}</Eyebrow>
      <div className="flex flex-wrap items-baseline gap-2">
        <Big>{now === null ? "—" : one(now)}</Big>
        <ChangeChip locale={locale} change={pointsChange(now, shown(seriesPrevious(s)))} unit="pts" />
      </div>
      <p className={NOTE}>{t(locale, "admin", "usage.ops.service.unknownNote")}</p>
      <DayBars locale={locale} label={label} points={s.points} days={days} height={80} format={one} />
    </UsageCard>
  );
}

/** The three vote totals, or null when no ranking was voted on. */
function votes(data: UsageOperations): { ai: number; algo: number; same: number; all: number } {
  const n = (s: Series): number => shown(total(s)) ?? 0;
  const { ai, algo, same } = data.ai_votes;
  return { ai: n(ai), algo: n(algo), same: n(same), all: n(ai) + n(algo) + n(same) };
}

function VoteSplit({ locale, data }: { readonly locale: Locale; readonly data: UsageOperations }): ReactElement {
  const v = votes(data);
  const share = (n: number): string => (v.all === 0 ? "—" : percent(locale, Math.round((n / v.all) * 100)));
  const part = (n: number, color: string): ReactNode =>
    n > 0 && <div className={color} style={{ flex: `${String(n)} 1 0` }} />;
  return (
    <>
      <div
        role="img"
        aria-label={t(locale, "admin", "usage.ops.service.votesLabel")}
        className="flex h-3 gap-0.5 overflow-hidden rounded-full bg-panel"
      >
        {part(v.ai, "bg-accent")}
        {part(v.algo, "bg-muted")}
        {part(v.same, "bg-border")}
      </div>
      <div className="flex flex-wrap gap-x-4 gap-y-1.5 text-[13px] text-muted">
        <span>{t(locale, "admin", "usage.ops.service.aiBetter", { pct: share(v.ai) })}</span>
        <span>{t(locale, "admin", "usage.ops.service.regularBetter", { pct: share(v.algo) })}</span>
        <span>{t(locale, "admin", "usage.ops.service.same", { pct: share(v.same) })}</span>
      </div>
    </>
  );
}

function AiCard({ locale, data, days }: Props): ReactElement {
  return (
    <UsageCard grow="flex-[1_1_240px]">
      <Eyebrow>{t(locale, "admin", "usage.ops.service.ai")}</Eyebrow>
      <div className="flex flex-wrap items-baseline gap-2">
        <Big>{totalText(locale, data.ai_runs)}</Big>
        <ChangeChip locale={locale} change={data.ai_runs.change} />
      </div>
      <p className={NOTE}>
        {t(locale, "admin", "usage.ops.service.aiNote", { count: formatNumber(locale, votes(data).all) })}
      </p>
      <VoteSplit locale={locale} data={data} />
      <DayBars
        locale={locale}
        label={t(locale, "admin", "usage.ops.service.aiLabel")}
        points={data.ai_runs.points}
        days={days}
        height={64}
      />
    </UsageCard>
  );
}

function Counted({
  locale,
  series,
  note,
}: {
  readonly locale: Locale;
  readonly series: Series;
  readonly note: string;
}): ReactElement {
  return (
    <div className="flex flex-col gap-0.5">
      <div className="flex items-baseline gap-2">
        <Big>{totalText(locale, series)}</Big>
        <ChangeChip locale={locale} change={series.change} />
      </div>
      <p className={NOTE}>{note}</p>
    </div>
  );
}

function ReviewsCard({ locale, data, days }: Props): ReactElement {
  const average = data.reviews_average;
  const reviewsNote =
    average === null
      ? t(locale, "admin", "usage.ops.service.reviewsNoAverage")
      : t(locale, "admin", "usage.ops.service.reviewsNote", {
          average: formatNumber(locale, average, { maximumFractionDigits: 1 }),
        });
  const reportsNote = t(locale, "admin", "usage.ops.service.reportsNote", {
    count: formatNumber(locale, data.job_reports_open),
  });
  return (
    <UsageCard grow="flex-[1_1_240px]">
      <Eyebrow>{t(locale, "admin", "usage.ops.service.reviews")}</Eyebrow>
      <div className="flex flex-wrap gap-x-8 gap-y-4">
        <Counted locale={locale} series={data.reviews} note={reviewsNote} />
        <Counted locale={locale} series={data.job_reports} note={reportsNote} />
      </div>
      <DayBars
        locale={locale}
        label={t(locale, "admin", "usage.ops.service.reviewsLabel")}
        points={addPoints(data.reviews.points, data.job_reports.points)}
        days={days}
        height={64}
      />
    </UsageCard>
  );
}

function UsersCard({ locale, data, days }: Props): ReactElement {
  const { active, cap, waitlist } = data.users;
  return (
    <UsageCard grow="flex-[1_1_240px]">
      <Eyebrow>{t(locale, "admin", "usage.ops.service.users")}</Eyebrow>
      <div className="flex flex-wrap items-baseline gap-2">
        <BigCell locale={locale} cell={active} />
        {cap !== null && (
          <span className="text-[14px] text-muted">
            {t(locale, "admin", "usage.ops.service.cap", { cap: formatNumber(locale, cap) })}
          </span>
        )}
      </div>
      {cap !== null && cap > 0 && (
        <Meter label={t(locale, "admin", "usage.ops.service.capLabel")} now={(active / cap) * 100} />
      )}
      <div className="flex items-baseline gap-2 text-[14px]">
        <span>
          {t(locale, "admin", "usage.ops.service.waitlist")} <strong>{formatNumber(locale, waitlist)}</strong>
        </span>
        <ChangeChip locale={locale} change={data.waitlist.change} />
      </div>
      <DayBars
        locale={locale}
        label={t(locale, "admin", "usage.ops.service.waitlistLabel")}
        points={data.waitlist.points}
        days={days}
        height={64}
      />
    </UsageCard>
  );
}

export function ServiceSection(props: Props): ReactElement {
  const { locale } = props;
  return (
    <>
      <SectionTitle
        title={t(locale, "admin", "usage.ops.service.title")}
        note={t(locale, "admin", "usage.ops.service.subtitle")}
      />
      <div className="flex flex-wrap gap-4">
        <JobsCard {...props} />
        <UnknownCard {...props} />
      </div>
      <div className="flex flex-wrap gap-4">
        <AiCard {...props} />
        <ReviewsCard {...props} />
        <UsersCard {...props} />
      </div>
    </>
  );
}
