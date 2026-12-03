import { t } from "@/i18n/dictionaries";
import { formatNumber } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";
import type { CountryStats } from "@/lib/country-stats";

import { BreakdownCard } from "./breakdown-card";
import { roleFamilyLabel } from "./humanize-role-family";

const WORK_MODE_KEYS = ["remote", "hybrid", "onsite"] as const;

function workModeRows(locale: Locale, byWorkMode: CountryStats["by_work_mode"]): { label: string; value: string }[] {
  // eslint-disable-next-line security/detect-object-injection -- key is drawn from the fixed WORK_MODE_KEYS tuple above, never external input.
  return WORK_MODE_KEYS.filter((key) => byWorkMode[key] !== undefined).map((key) => ({
    label: t(locale, "countries", `workMode.${key}`),
    // eslint-disable-next-line security/detect-object-injection -- key is drawn from the fixed WORK_MODE_KEYS tuple above, never external input.
    value: formatNumber(locale, byWorkMode[key] ?? 0),
  }));
}

function roleFamilyRows(
  locale: Locale,
  byRoleFamily: CountryStats["by_role_family"],
): { label: string; value: string }[] {
  return Object.entries(byRoleFamily).map(([key, count]) => ({
    label: roleFamilyLabel(locale, key),
    value: formatNumber(locale, count),
  }));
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
    <div className="grid gap-3 sm:grid-cols-2">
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
