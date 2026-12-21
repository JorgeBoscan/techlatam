import type { ReactElement } from "react";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import { money } from "../admin-tiles";
import { type UsageOperations } from "./usage-model";
import { CardHead, Meter, NOTE, UsageCard } from "./usage-parts";

/**
 * Spend this month (Q9, answered (a) 2026-12-21: the meter is AWS against its ceiling, the note says AWS and AI together
 * pause the service, a 0 ceiling has no meter, a bar clamps at 100 %). Everything about how a spend reads sits in
 * this file and the `usage.ops.spend.*` keys, so another answer is one small change here: the 80 % rule, the limit a
 * meter is measured against, and the notes.
 */
export const SPEND_WARN_PCT = 80;

/** A spend as a percent of its limit; null when it is unavailable or the limit is 0. */
export function spendPercent(used: number | null, limit: number): number | null {
  return used === null || limit <= 0 ? null : (used / limit) * 100;
}

export const isHot = (percent: number | null): boolean => percent !== null && percent > SPEND_WARN_PCT;

type Spend = UsageOperations["spend"];

function note(locale: Locale, hot: boolean, limit: number, pauses: boolean): string {
  if (!hot) return t(locale, "admin", "usage.ops.spend.under");
  return pauses
    ? t(locale, "admin", "usage.ops.spend.overPause", { limit: money(locale, limit, 0) })
    : t(locale, "admin", "usage.ops.spend.over", { limit: money(locale, limit, 0) });
}

function spendAmount(locale: Locale, used: number | null, limit: number): string {
  if (used === null) return "—";
  if (limit <= 0) return money(locale, used, 2);
  return t(locale, "admin", "usage.ops.spend.amount", { used: money(locale, used, 2), limit: money(locale, limit, 0) });
}

function spendNote(
  locale: Locale,
  s: { used: number | null; limit: number; hot: boolean; pauses: boolean; noLimit: boolean },
): string {
  if (s.used === null) return t(locale, "admin", "usage.ops.spend.unavailable");
  if (s.noLimit) return t(locale, "admin", "usage.ops.spend.noPause");
  return note(locale, s.hot, s.limit, s.pauses);
}

function SpendRow({
  locale,
  name,
  used,
  limit,
  pauses,
}: {
  readonly locale: Locale;
  readonly name: string;
  readonly used: number | null;
  readonly limit: number;
  readonly pauses: boolean;
}): ReactElement {
  const percent = spendPercent(used, limit);
  const hot = isHot(percent);
  const ink = hot ? "text-danger" : "text-muted";
  // A 0 limit means no automatic pause: the amount alone, no meter, and the note says so (Q9, maintainer 2026-12-21).
  const noLimit = used !== null && limit <= 0;
  const amount = spendAmount(locale, used, limit);
  const text = spendNote(locale, { used, limit, hot, pauses, noLimit });
  return (
    <div className="flex flex-col gap-1.5">
      <div className="flex justify-between gap-2 text-[14px]">
        <span className="font-semibold">{name}</span>
        <span className={`font-semibold ${ink}`}>{amount}</span>
      </div>
      {percent === null ? (
        <div aria-hidden="true" className="h-2.5 rounded-full bg-panel" />
      ) : (
        <Meter label={name} now={percent} danger={hot} />
      )}
      <span className={`text-[12px] ${ink}`}>{text}</span>
    </div>
  );
}

/** AWS and AI against their limits, danger ink above 80 % of a limit; an AWS figure that is not available says so. */
export function SpendCard({ locale, spend }: { readonly locale: Locale; readonly spend: Spend }): ReactElement {
  return (
    <UsageCard grow="flex-[1_1_280px]">
      <CardHead title={t(locale, "admin", "usage.ops.spend.title")} />
      <SpendRow
        locale={locale}
        name={t(locale, "admin", "usage.ops.spend.aws")}
        used={spend.aws_month_usd}
        limit={spend.aws_ceiling_usd}
        pauses
      />
      <SpendRow
        locale={locale}
        name={t(locale, "admin", "usage.ops.spend.ai")}
        used={spend.ai_month_usd}
        limit={spend.ai_budget_usd}
        pauses={false}
      />
      <p className={NOTE}>{t(locale, "admin", "usage.ops.spend.footer")}</p>
    </UsageCard>
  );
}
