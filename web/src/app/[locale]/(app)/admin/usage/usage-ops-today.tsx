import type { ReactElement } from "react";

import { t } from "@/i18n/dictionaries";
import { formatNumber } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";

import { utcHm } from "./usage-format";
import { findHiddenK, ratioChange, type UsageOperations } from "./usage-model";
import { Big, BigCell, ChangeChip, Eyebrow, HiddenLegend, NOTE, SectionTitle, UsageCard } from "./usage-parts";

/** "Today" (AdminUsage.dc.html): since midnight UTC, three cards. The changes compare with yesterday. */
function visitorsNote(locale: Locale, time: string | null): string {
  return time === null
    ? t(locale, "admin", "usage.ops.today.counted")
    : t(locale, "admin", "usage.ops.today.countedAt", { time });
}

function visitorsText(locale: Locale, count: number | null, empty: boolean): string {
  if (count !== null) return formatNumber(locale, count);
  return empty ? "—" : t(locale, "admin", "usage.ops.today.notCounted");
}

function VisitorsCard({
  locale,
  today,
  empty,
}: {
  readonly locale: Locale;
  readonly today: UsageOperations["today"];
  readonly empty: boolean;
}): ReactElement {
  return (
    <UsageCard grow="flex-[1_1_200px]">
      <Eyebrow>{t(locale, "admin", "usage.ops.today.visitors")}</Eyebrow>
      <div className="flex flex-wrap items-baseline gap-2">
        <Big>{visitorsText(locale, today.unique_visitors, empty)}</Big>
      </div>
      <p className={NOTE}>{visitorsNote(locale, today.summary_time_utc)}</p>
    </UsageCard>
  );
}

function ActiveCard({
  locale,
  today,
}: {
  readonly locale: Locale;
  readonly today: UsageOperations["today"];
}): ReactElement {
  return (
    <UsageCard grow="flex-[1_1_200px]">
      <Eyebrow>{t(locale, "admin", "usage.ops.today.active")}</Eyebrow>
      <div className="flex flex-wrap items-baseline gap-2">
        <BigCell locale={locale} cell={today.active_users} />
        <ChangeChip locale={locale} change={ratioChange(today.active_users, today.previous_active_users)} />
      </div>
      <p className={NOTE}>{t(locale, "admin", "usage.ops.today.activeNote")}</p>
    </UsageCard>
  );
}

function SignupsCard({ locale, data }: { readonly locale: Locale; readonly data: UsageOperations }): ReactElement {
  const { today, signup_burst_threshold: threshold } = data;
  const burst = today.signup_burst; // the server decides, from the exact count
  const note = burst ? "usage.ops.today.burst" : "usage.ops.today.burstLimit";
  return (
    <UsageCard grow="flex-[1_1_200px]" warn={burst} testId="usage-signups">
      <Eyebrow>{t(locale, "admin", "usage.ops.today.signups")}</Eyebrow>
      <div className="flex flex-wrap items-baseline gap-2">
        <BigCell locale={locale} cell={today.signups} danger={burst} />
        <ChangeChip locale={locale} change={ratioChange(today.signups, today.previous_signups)} />
      </div>
      {threshold > 0 && (
        <p className={NOTE}>{t(locale, "admin", note, { threshold: formatNumber(locale, threshold) })}</p>
      )}
    </UsageCard>
  );
}

export function TodaySection({
  locale,
  data,
  empty,
}: {
  readonly locale: Locale;
  readonly data: UsageOperations;
  readonly empty: boolean;
}): ReactElement {
  const k = findHiddenK([data.today.active_users, data.today.signups]);
  return (
    <>
      <SectionTitle
        title={t(locale, "admin", "usage.ops.today.title")}
        note={t(locale, "admin", "usage.ops.today.since", { time: utcHm(locale, data.generated_at) })}
      />
      <div className="flex flex-wrap gap-3">
        <VisitorsCard locale={locale} today={data.today} empty={empty} />
        <ActiveCard locale={locale} today={data.today} />
        <SignupsCard locale={locale} data={data} />
      </div>
      {k !== undefined && <HiddenLegend locale={locale} k={k} />}
    </>
  );
}
