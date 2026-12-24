"use client";

import { notFound } from "next/navigation";
import { type KeyboardEvent, type ReactElement, useRef, useState } from "react";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { ApiError } from "@/lib/api-client";
import {
  type UsageRange,
  useUsageCVStatistics,
  useUsageOperations,
  useUsageProduct,
  useUsageTraffic,
} from "@/lib/queries/admin-usage";
import { useSession } from "@/lib/queries/me";

import { H1 } from "../admin-card";
import { AdminFrame } from "../admin-frame";
import { CvTab } from "./usage-cv";
import type { CVStatistics } from "./usage-cv-model";
import { utcStamp } from "./usage-format";
import {
  noPrevious,
  opsChanges,
  productChanges,
  trafficChanges,
  type UsageOperations,
  type UsageProduct,
  type UsageTraffic,
} from "./usage-model";
import { OperationsTab } from "./usage-ops";
import { NOTE } from "./usage-parts";
import { ProductTab } from "./usage-product";
import { LoadFailed, Loading, NoPreviousNote } from "./usage-states";
import { TrafficTab } from "./usage-traffic";

/** Admin › Usage (F15, `docs/design/pages/AdminUsage.dc.html`): four tabs, one range, totals only. */
type Tab = "ops" | "traffic" | "product" | "cv";
const TABS: readonly Tab[] = ["ops", "traffic", "product", "cv"];
const RANGES: readonly UsageRange[] = [7, 30, 90];
const tabId = (tab: Tab): string => `tu-tab-${tab}`;

function Heading({
  locale,
  range,
  onRange,
}: {
  readonly locale: Locale;
  readonly range: UsageRange;
  readonly onRange: (r: UsageRange) => void;
}): ReactElement {
  return (
    <div className="flex flex-wrap items-end justify-between gap-3">
      <div className="flex flex-col gap-1.5">
        <h1 className={H1}>{t(locale, "admin", "usage.title")}</h1>
        <p className={NOTE}>{t(locale, "admin", "usage.subtitle")}</p>
      </div>
      <div
        role="group"
        aria-label={t(locale, "admin", "usage.range.label")}
        className="flex flex-wrap items-center gap-1.5"
      >
        <span className="mr-0.5 text-[13px] text-muted">{t(locale, "admin", "usage.range.label")}</span>
        {RANGES.map((r) => (
          <button
            key={r}
            type="button"
            aria-pressed={r === range}
            onClick={() => {
              onRange(r);
            }}
            className={`box-border min-h-11 min-w-16 cursor-pointer rounded-lg border px-3 py-[9px] text-[14px] font-semibold whitespace-nowrap ${r === range ? "border-accent bg-accent text-on-accent" : "border-border bg-surface text-text"}`}
          >
            {t(locale, "admin", "usage.range.days", { count: r })}
          </button>
        ))}
      </div>
    </div>
  );
}

function Tabs({
  locale,
  tab,
  onTab,
}: {
  readonly locale: Locale;
  readonly tab: Tab;
  readonly onTab: (t: Tab) => void;
}): ReactElement {
  const refs = useRef(new Map<Tab, HTMLButtonElement>());
  const move = (e: KeyboardEvent, from: Tab): void => {
    const at = TABS.indexOf(from);
    const to = { ArrowRight: at + 1, ArrowLeft: at - 1, Home: 0, End: TABS.length - 1 }[e.key];
    if (to === undefined) return;
    e.preventDefault();
    const next = TABS.at((to + TABS.length) % TABS.length);
    if (next === undefined) return;
    onTab(next);
    refs.current.get(next)?.focus();
  };
  return (
    <div
      role="tablist"
      aria-label={t(locale, "admin", "usage.tabs.label")}
      className="flex gap-1 border-b border-border max-[640px]:overflow-x-auto max-[640px]:[scrollbar-width:none] max-[640px]:[&::-webkit-scrollbar]:hidden"
    >
      {TABS.map((id) => (
        <button
          key={id}
          ref={(el) => {
            if (el) refs.current.set(id, el);
          }}
          type="button"
          role="tab"
          id={tabId(id)}
          aria-selected={id === tab}
          aria-controls="tu-panel"
          tabIndex={id === tab ? 0 : -1}
          onClick={() => {
            onTab(id);
          }}
          onKeyDown={(e) => {
            move(e, id);
          }}
          className={`-mb-px min-h-11 cursor-pointer border-0 border-b-2 bg-transparent px-3.5 py-2.5 font-[inherit] text-[15px] font-semibold max-[640px]:flex-none max-[640px]:px-2 max-[640px]:text-[14px] max-[640px]:whitespace-nowrap ${id === tab ? "border-accent text-text" : "border-transparent text-muted"}`}
        >
          {t(locale, "admin", `usage.tabs.${id}`)}
        </button>
      ))}
    </div>
  );
}

function Generated({
  locale,
  at,
  days,
  traffic = false,
}: {
  readonly locale: Locale;
  readonly at: string;
  readonly days: number;
  readonly traffic?: boolean;
}): ReactElement {
  const key = traffic ? "usage.generatedTraffic" : "usage.generated";
  return <p className={NOTE}>{t(locale, "admin", key, { time: `${utcStamp(locale, at)} UTC`, days })}</p>;
}

interface TabProps {
  readonly locale: Locale;
  readonly range: UsageRange;
}

function OpsBody({ locale, range, data }: TabProps & { readonly data: UsageOperations }): ReactElement {
  const generated = <Generated locale={locale} at={data.generated_at} days={range} />;
  const none = noPrevious(opsChanges(data));
  return (
    <>
      {none && <NoPreviousNote locale={locale} />}
      <OperationsTab locale={locale} data={data} days={range} generated={generated} empty={none} />
    </>
  );
}

function TrafficBody({
  locale,
  range,
  data,
  ops,
}: TabProps & { readonly data: UsageTraffic; readonly ops: UsageOperations | undefined }): ReactElement {
  const generated = <Generated locale={locale} at={data.generated_at} days={range} traffic />;
  return (
    <>
      {noPrevious(trafficChanges(data)) && <NoPreviousNote locale={locale} />}
      <TrafficTab locale={locale} data={data} ops={ops} days={range} generated={generated} />
    </>
  );
}

function ProductBody({ locale, range, data }: TabProps & { readonly data: UsageProduct }): ReactElement {
  const generated = <Generated locale={locale} at={data.generated_at} days={range} />;
  return (
    <>
      {noPrevious(productChanges(data)) && <NoPreviousNote locale={locale} />}
      <ProductTab locale={locale} data={data} days={range} generated={generated} />
    </>
  );
}

interface QueryLike<T> {
  readonly data: T | undefined;
  readonly error: unknown;
  readonly isError: boolean;
  readonly refetch: () => Promise<unknown>;
}

/** One tab's query: a 403 is a 404 page, a failure is the error card, no data yet is the skeleton. */
function Gate<T>({
  locale,
  query,
  render,
}: {
  readonly locale: Locale;
  readonly query: QueryLike<T>;
  readonly render: (data: T) => ReactElement;
}): ReactElement {
  if (query.error instanceof ApiError && query.error.status === 403) notFound();
  if (query.isError) return <Failure locale={locale} error={query.error} retry={query.refetch} />;
  return query.data === undefined ? <Loading locale={locale} /> : render(query.data);
}

function Body({ locale, tab, range }: TabProps & { readonly tab: Tab }): ReactElement {
  const admin = useSession().data?.role === "admin";
  const ops = useUsageOperations(range, admin && (tab === "ops" || tab === "traffic"));
  const traffic = useUsageTraffic(range, admin && tab === "traffic");
  const product = useUsageProduct(range, admin && tab === "product");
  const cv = useUsageCVStatistics(range, admin && tab === "cv");
  if (tab === "traffic") {
    const render = (data: UsageTraffic): ReactElement => (
      <TrafficBody locale={locale} range={range} data={data} ops={ops.data} />
    );
    return <Gate locale={locale} query={traffic} render={render} />;
  }
  if (tab === "cv") {
    const render = (data: CVStatistics): ReactElement => <CvTab locale={locale} data={data} />;
    return <Gate locale={locale} query={cv} render={render} />;
  }
  if (tab === "product") {
    const render = (data: UsageProduct): ReactElement => <ProductBody locale={locale} range={range} data={data} />;
    return <Gate locale={locale} query={product} render={render} />;
  }
  const render = (data: UsageOperations): ReactElement => <OpsBody locale={locale} range={range} data={data} />;
  return <Gate locale={locale} query={ops} render={render} />;
}

function Failure({
  locale,
  error,
  retry,
}: {
  readonly locale: Locale;
  readonly error: unknown;
  readonly retry: () => Promise<unknown>;
}): ReactElement {
  const code = error instanceof ApiError ? error.code : "unknown";
  return (
    <LoadFailed
      locale={locale}
      code={code}
      retry={() => {
        void retry();
      }}
    />
  );
}

function Panel({ locale, tab, range }: TabProps & { readonly tab: Tab }): ReactElement {
  return (
    <div id="tu-panel" role="tabpanel" aria-labelledby={tabId(tab)} className="flex flex-col gap-5">
      <Body locale={locale} tab={tab} range={range} />
    </div>
  );
}

export function AdminUsage({ locale }: { readonly locale: Locale }): ReactElement | null {
  const session = useSession();
  const [tab, setTab] = useState<Tab>("ops");
  const [range, setRange] = useState<UsageRange>(7);
  if (session.isPending) return null;
  if (session.data && session.data.role !== "admin") notFound();
  return (
    <AdminFrame locale={locale} current="usage">
      <Heading locale={locale} range={range} onRange={setRange} />
      <Tabs locale={locale} tab={tab} onTab={setTab} />
      <Panel locale={locale} tab={tab} range={range} />
    </AdminFrame>
  );
}
