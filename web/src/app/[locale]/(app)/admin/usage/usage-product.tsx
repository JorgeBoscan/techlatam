import type { ReactElement, ReactNode } from "react";

import type { Locale } from "@/i18n/locales";

import { FunnelCard, RetentionCard } from "./usage-funnel";
import { findHiddenK, type UsageProduct } from "./usage-model";
import { HiddenLegend } from "./usage-parts";
import { ChannelsSection, UseTables } from "./usage-product-use";
import { SourceValueCard } from "./usage-source-value";

/** The Product tab (AdminUsage.dc.html `tabProduct`). */
export function ProductTab({
  locale,
  data,
  days,
  generated,
}: {
  readonly locale: Locale;
  readonly data: UsageProduct;
  readonly days: number;
  readonly generated: ReactNode;
}): ReactElement {
  const k = findHiddenK(data);
  return (
    <div className="flex flex-col gap-5">
      {generated}
      <div className="flex flex-wrap gap-4">
        <FunnelCard locale={locale} data={data} />
      </div>
      <div className="flex flex-wrap gap-4">
        <RetentionCard locale={locale} data={data} />
      </div>
      <UseTables locale={locale} data={data} />
      <ChannelsSection locale={locale} data={data} days={days} />
      <div className="flex flex-wrap gap-4">
        <SourceValueCard locale={locale} data={data} />
      </div>
      {k !== undefined && <HiddenLegend locale={locale} k={k} />}
    </div>
  );
}
