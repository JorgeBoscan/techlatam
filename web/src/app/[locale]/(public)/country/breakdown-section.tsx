import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import type { CountryView } from "@/lib/country-stats/page-data";
import { share } from "@/lib/country-stats/page-data";
import type { CountryStats } from "@/lib/country-stats/types";

import { BreakdownCard, type BreakdownRow } from "./breakdown-card";
import { RoleFamilyCard } from "./role-family-card";

const WORK_MODE_KEYS = ["remote", "hybrid", "onsite"] as const;

/** The "By work mode" rows: the modes the file has, in the fixed order, each with its share of the modes' total. */
export function workModeRows(locale: Locale, byWorkMode: CountryStats["by_work_mode"]): BreakdownRow[] {
  const modes = WORK_MODE_KEYS.flatMap((key) => {
    // eslint-disable-next-line security/detect-object-injection -- key is drawn from the fixed WORK_MODE_KEYS tuple above, never external input.
    const count = byWorkMode[key];
    return count === undefined ? [] : [{ key, count }];
  });
  const total = modes.reduce((sum, m) => sum + m.count, 0);
  return modes.map((m) => ({
    key: m.key,
    label: t(locale, "countries", `workMode.${m.key}`),
    count: m.count,
    share: share(m.count, total),
  }));
}

/** "By work mode" and "By role family" (F19), side by side. Both tolerate an empty map (T045's sparse-data edge case). */
export function BreakdownSection({
  locale,
  view,
}: {
  readonly locale: Locale;
  readonly view: CountryView;
}): React.ReactElement {
  return (
    <div className="flex flex-wrap gap-4">
      <BreakdownCard
        locale={locale}
        heading={t(locale, "countries", "workMode.heading")}
        rows={workModeRows(locale, view.byWorkMode)}
        empty={t(locale, "countries", "roleFamily.empty")}
      />
      <RoleFamilyCard locale={locale} iso2={view.iso2} roles={view.roles} />
    </div>
  );
}
