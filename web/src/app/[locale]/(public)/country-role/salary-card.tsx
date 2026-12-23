import { t } from "@/i18n/dictionaries";
import { formatNumber } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";
import type { BandRange, SeniorityBand } from "@/lib/country-stats/types";

import { CARD_HEADING_CLASS } from "../content-page";
import { InfoIcon } from "./icons";
import { salaryScale } from "./salary-scale";

const CARD =
  "box-border flex min-w-0 flex-[1_1_460px] flex-col gap-3 rounded-[18px] border border-border bg-surface p-4 min-[641px]:p-6";

interface Props {
  readonly locale: Locale;
  readonly typeName: string;
  readonly countryName: string;
  /** US$ jobs with a stated amount, any band: the "N" in the card's sentences. */
  readonly usdSalariedJobs: number;
  readonly bands: Readonly<Record<string, BandRange>> | undefined;
  readonly seniorityBands: readonly SeniorityBand[];
  readonly minSalariedJobs: number;
}

function plural(locale: Locale, base: "intro" | "hiddenBody", count: number, params: Record<string, string>): string {
  const form = count === 1 ? "one" : "other";
  const key = `role.salary.${base}.${form}` as const;
  return t(locale, "countries", key, { ...params, count: formatNumber(locale, count) });
}

/**
 * "Typical salary ranges" (CountryRole.dc.html): one row per seniority band the figures file carries, each a bar from
 * the band's p25 to its p75 on one shared scale, with "US$p25–p75"; with no band in the file, the dashed "Not enough
 * salaries yet" note instead. The file decides: nothing here re-checks a threshold.
 */
export function SalaryCard(props: Props): React.ReactElement {
  const { locale, bands } = props;
  const scale =
    bands === undefined
      ? undefined
      : salaryScale(
          bands,
          props.seniorityBands.map((b) => b.key),
        );
  return (
    <div className={CARD}>
      <h2 className={CARD_HEADING_CLASS}>{t(locale, "countries", "role.salary.heading")}</h2>
      {scale === undefined || scale.bars.length === 0 ? <Hidden {...props} /> : <Shown {...props} scale={scale} />}
    </div>
  );
}

function Hidden({ locale, typeName, countryName, usdSalariedJobs, minSalariedJobs }: Props): React.ReactElement {
  return (
    <div role="note" className="flex items-start gap-3 rounded-xl border border-dashed border-border p-4">
      <InfoIcon className="mt-0.5 flex-none text-muted" />
      <div className="flex flex-col gap-1">
        <strong className="text-[15px]">{t(locale, "countries", "role.salary.hiddenTitle")}</strong>
        <p className="m-0 text-[14px] leading-[1.6] text-muted">
          {plural(locale, "hiddenBody", usdSalariedJobs, {
            type: typeName,
            country: countryName,
            min: formatNumber(locale, minSalariedJobs),
          })}
        </p>
      </div>
    </div>
  );
}

function Shown({
  locale,
  typeName,
  usdSalariedJobs,
  seniorityBands,
  scale,
}: Props & { readonly scale: ReturnType<typeof salaryScale> }): React.ReactElement {
  // eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union, never external input.
  const label = (key: string): string => seniorityBands.find((b) => b.key === key)?.labels[locale] ?? key;
  const usd = (value: number): string =>
    t(locale, "countries", "role.salary.scale", { value: formatNumber(locale, value) });
  return (
    <div className="flex flex-col gap-3">
      <p className="m-0 text-[13px] leading-[1.6] text-muted">
        {plural(locale, "intro", usdSalariedJobs, { type: typeName })}
      </p>
      {scale.bars.map((bar) => (
        <div key={bar.key} className="flex items-center gap-3 text-[14px]">
          <span className="flex-[0_0_110px]">{label(bar.key)}</span>
          <div aria-hidden="true" className="relative h-3.5 flex-auto rounded-[4px] bg-panel">
            <div
              className="absolute top-0 bottom-0 rounded-[4px] bg-accent"
              style={{ left: `${String(bar.start)}%`, right: `${String(100 - bar.end)}%` }}
            />
          </div>
          <span className="flex-[0_0_132px] text-right whitespace-nowrap text-muted">
            {t(locale, "countries", "role.salary.range", {
              min: formatNumber(locale, bar.p25),
              max: formatNumber(locale, bar.p75),
            })}
          </span>
        </div>
      ))}
      <div aria-hidden="true" className="flex justify-between gap-2 pr-[144px] pl-[122px] text-[12px] text-muted">
        <span>{usd(scale.min)}</span>
        <span>{usd(scale.max)}</span>
      </div>
    </div>
  );
}
