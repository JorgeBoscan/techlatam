import { t } from "@/i18n/dictionaries";
import { formatNumber } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";
import type { CountryStats } from "@/lib/country-stats";

import { BreakdownCard } from "./breakdown-card";
import { roleFamilyLabel } from "./humanize-role-family";

const WORK_MODE_KEYS = ["remote", "hybrid", "onsite"] as const;

interface Row {
  readonly label: string;
  readonly value: string;
  /** The row's share of the card's total, 0-100: the width of its bar. */
  readonly share: number;
}

function withShares(locale: Locale, entries: readonly { label: string; count: number }[]): Row[] {
  const total = entries.reduce((sum, entry) => sum + entry.count, 0);
  return entries.map(({ label, count }) => ({
    label,
    value: formatNumber(locale, count),
    share: total === 0 ? 0 : Math.round((count / total) * 1000) / 10,
  }));
}

function workModeRows(locale: Locale, byWorkMode: CountryStats["by_work_mode"]): Row[] {
  return withShares(
    locale,
    // eslint-disable-next-line security/detect-object-injection -- key is drawn from the fixed WORK_MODE_KEYS tuple above, never external input.
    WORK_MODE_KEYS.filter((key) => byWorkMode[key] !== undefined).map((key) => ({
      label: t(locale, "countries", `workMode.${key}`),
      // eslint-disable-next-line security/detect-object-injection -- key is drawn from the fixed WORK_MODE_KEYS tuple above, never external input.
      count: byWorkMode[key] ?? 0,
    })),
  );
}

function roleFamilyRows(locale: Locale, byRoleFamily: CountryStats["by_role_family"]): Row[] {
  return withShares(
    locale,
    Object.entries(byRoleFamily).map(([key, count]) => ({ label: roleFamilyLabel(locale, key), count })),
  );
}

/** "By work mode" and "By role family" (F19), side by side. Both tolerate an empty map (T045's sparse-data edge case). */
export function BreakdownSection({
  locale,
  country,
}: {
  readonly locale: Locale;
  readonly country: CountryStats;
}): React.ReactElement {
  return (
    <div className="flex flex-wrap gap-4">
      <BreakdownCard
        heading={t(locale, "countries", "workMode.heading")}
        rows={workModeRows(locale, country.by_work_mode)}
        empty={t(locale, "countries", "roleFamily.empty")}
      />
      <BreakdownCard
        heading={t(locale, "countries", "roleFamily.heading")}
        rows={roleFamilyRows(locale, country.by_role_family)}
        empty={t(locale, "countries", "roleFamily.empty")}
      />
    </div>
  );
}
