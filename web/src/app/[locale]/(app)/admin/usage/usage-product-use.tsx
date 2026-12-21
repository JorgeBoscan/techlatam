import type { ReactElement } from "react";

import { t, tOptional } from "@/i18n/dictionaries";
import { formatNumber } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";
import { siteOrigin } from "@/lib/seo/site";

import { DayBars, Sparkline } from "./usage-charts";
import { hostOf, humanise, percent } from "./usage-format";
import { findHiddenK, ratioChange, retentionCell, type UsageProduct } from "./usage-model";
import {
  Big,
  BigCell,
  CardHead,
  ChangeChip,
  Eyebrow,
  FewerThanK,
  HiddenLegend,
  NOTE,
  SectionTitle,
  UsageCard,
} from "./usage-parts";
import { DataTable, Td, Th } from "./usage-table";

/** Daily views per screen, daily calls per MCP tool, and the website against the AI app. */
type Screens = UsageProduct["screens"];
type Tools = UsageProduct["tools"];

/** The screens the design draws, in its order; the others the API counts follow them, in this order. */
const SCREEN_ORDER = [
  "today",
  "job",
  "applications",
  "profile",
  "connect",
  "ai_run",
  "settings",
  "jobs",
  "add_job",
  "onboarding",
  "oauth_consent",
  "privacy",
];

const rank = (screen: string): number => {
  const i = SCREEN_ORDER.indexOf(screen);
  return i === -1 ? SCREEN_ORDER.length : i;
};

export const orderScreens = (rows: Screens): Screens => [...rows].sort((a, b) => rank(a.screen) - rank(b.screen));

/** Tools by calls, high to low, ties by name. */
export const orderTools = (rows: Tools): Tools =>
  [...rows].sort((a, b) => b.calls - a.calls || a.tool.localeCompare(b.tool));

interface UseRow {
  readonly key: string;
  readonly name: ReactElement | string;
  readonly points: UsageProduct["screens"][number]["points"];
  readonly total: number;
  readonly previous: number | null;
}

function UseTable({
  locale,
  title,
  first,
  rows,
}: {
  readonly locale: Locale;
  readonly title: string;
  readonly first: string;
  readonly rows: readonly UseRow[];
}): ReactElement {
  return (
    <UsageCard grow="flex-[1_1_420px]">
      <CardHead title={title} />
      <DataTable
        locale={locale}
        head={[
          <Th key="n" width="38%">
            {first}
          </Th>,
          <Th key="p" width="30%">
            {t(locale, "admin", "usage.product.screens.perDay")}
          </Th>,
          <Th key="t" width="14%" right>
            {t(locale, "admin", "usage.product.screens.total")}
          </Th>,
          <Th key="c" width="18%" right>
            {t(locale, "admin", "usage.product.screens.change")}
          </Th>,
        ]}
        rows={rows.map((r) => (
          <tr key={r.key}>
            <Th row>{r.name}</Th>
            <Td>
              <Sparkline points={r.points} />
            </Td>
            <Td right>{formatNumber(locale, r.total)}</Td>
            <Td right>
              <ChangeChip locale={locale} change={ratioChange(r.total, r.previous)} />
            </Td>
          </tr>
        ))}
      />
    </UsageCard>
  );
}

export function UseTables({ locale, data }: { readonly locale: Locale; readonly data: UsageProduct }): ReactElement {
  const screens = orderScreens(data.screens).map((s) => ({
    key: s.screen,
    name: tOptional(locale, "admin", `usage.product.screens.names.${s.screen}`) ?? humanise(s.screen),
    points: s.points,
    total: s.views,
    previous: s.previous,
  }));
  const tools = orderTools(data.tools).map((s) => ({
    key: s.tool,
    name: <code className="font-mono text-[13px]">{s.tool}</code>,
    points: s.points,
    total: s.calls,
    previous: s.previous,
  }));
  return (
    <div className="flex flex-wrap gap-4">
      <UseTable
        locale={locale}
        title={t(locale, "admin", "usage.product.screens.title")}
        first={t(locale, "admin", "usage.product.screens.screen")}
        rows={screens}
      />
      <UseTable
        locale={locale}
        title={t(locale, "admin", "usage.product.tools.title")}
        first={t(locale, "admin", "usage.product.tools.tool")}
        rows={tools}
      />
    </div>
  );
}

type Channel = UsageProduct["channels"]["web"];

function Week4({ locale, channel }: { readonly locale: Locale; readonly channel: Channel }): ReactElement {
  const w4 = channel.retention_w4;
  if (w4 === null) return <Big>—</Big>;
  const cell = retentionCell(w4.size, w4.active, true);
  if (cell.kind === "hidden") return <FewerThanK locale={locale} k={cell.lt} />;
  return <Big>{cell.kind === "share" ? percent(locale, Math.round(cell.share * 100)) : "—"}</Big>;
}

function ChannelCard({
  locale,
  channel,
  eyebrow,
  label,
  foot,
  dau,
  days,
}: {
  readonly locale: Locale;
  readonly channel: Channel;
  readonly eyebrow: string;
  readonly label: string;
  readonly foot: string;
  readonly dau: UsageProduct["dau"]["web"];
  readonly days: number;
}): ReactElement {
  return (
    <UsageCard grow="flex-[1_1_380px]">
      <Eyebrow>{eyebrow}</Eyebrow>
      <div className="flex flex-wrap gap-x-8 gap-y-4">
        <div className="flex flex-col gap-0.5">
          <div className="flex items-baseline gap-2">
            <BigCell locale={locale} cell={channel.active_users} />
            <ChangeChip locale={locale} change={ratioChange(channel.active_users, channel.previous_active_users)} />
          </div>
          <p className={NOTE}>{t(locale, "admin", "usage.product.channels.active")}</p>
        </div>
        <div className="flex flex-col gap-0.5">
          <div className="flex items-baseline gap-2">
            <Week4 locale={locale} channel={channel} />
          </div>
          <p className={NOTE}>{t(locale, "admin", "usage.product.channels.w4")}</p>
        </div>
      </div>
      <DayBars locale={locale} label={label} points={dau.points} days={days} height={80} />
      <p className={NOTE}>{foot}</p>
    </UsageCard>
  );
}

export function ChannelsSection({
  locale,
  data,
  days,
}: {
  readonly locale: Locale;
  readonly data: UsageProduct;
  readonly days: number;
}): ReactElement {
  const host = hostOf(siteOrigin());
  const k = findHiddenK(data.channels);
  return (
    <>
      <SectionTitle
        title={t(locale, "admin", "usage.product.channels.title")}
        note={t(locale, "admin", "usage.product.channels.subtitle")}
      />
      <div className="flex flex-wrap gap-4">
        <ChannelCard
          locale={locale}
          channel={data.channels.web}
          eyebrow={t(locale, "admin", "usage.product.channels.web")}
          label={t(locale, "admin", "usage.product.channels.webLabel")}
          foot={
            host === null
              ? t(locale, "admin", "usage.product.channels.webFootNoHost")
              : t(locale, "admin", "usage.product.channels.webFoot", { host })
          }
          dau={data.dau.web}
          days={days}
        />
        <ChannelCard
          locale={locale}
          channel={data.channels.mcp}
          eyebrow={t(locale, "admin", "usage.product.channels.mcp")}
          label={t(locale, "admin", "usage.product.channels.mcpLabel")}
          foot={t(locale, "admin", "usage.product.channels.mcpFoot")}
          dau={data.dau.mcp}
          days={days}
        />
      </div>
      {k !== undefined && <HiddenLegend locale={locale} k={k} />}
    </>
  );
}
