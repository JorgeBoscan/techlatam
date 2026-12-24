import type { ReactElement, ReactNode } from "react";

import { formatNumber } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";

import {
  type CVStatistics,
  cvText,
  type FunnelStep,
  funnelSteps,
  notEnoughPeople,
  peopleCell,
  scaleToLargest,
  wholePercent,
} from "./usage-cv-model";
import { CvFooter, RolesCard, SkillsCard, TailoredTable } from "./usage-cv-tables";
import { dayLabel, percent } from "./usage-format";
import { isHidden, pointsChange, ratioChange } from "./usage-model";
import { Big, BigCell, CardHead, ChangeChip, Eyebrow, FewerThanK, NOTE, UsageCard } from "./usage-parts";

/** The CV statistics tab (AdminUsage.dc.html `tabCv`). Nothing about fewer than k people is ever drawn as a number. */
const LOCK = (
  <>
    <rect x="5" y="11" width="14" height="9" rx="2" />
    <path d="M8 11V8a4 4 0 0 1 8 0v3" />
  </>
);

const pct = (locale: Locale, rate: number): string => percent(locale, wholePercent(rate));

/** "[N] people have agreed to CV statistics · last update [date] · jobs applied to in the last [range]". */
function HeaderLine({ locale, data }: { readonly locale: Locale; readonly data: CVStatistics }): ReactElement {
  const people = peopleCell(data.consenting_users, data.min_group);
  return (
    <p className={NOTE}>
      {isHidden(people) ? <FewerThanK locale={locale} k={people.lt} /> : formatNumber(locale, people)}{" "}
      {cvText(locale, "headerRest", { date: dayLabel(locale, data.generated_at.slice(0, 10)), days: data.days })}
    </p>
  );
}

/** Fewer than k people agreed (or none yet): the card says so, with no count. */
function NotEnough({ locale, k }: { readonly locale: Locale; readonly k: number }): ReactElement {
  return (
    <div className="box-border min-w-0 rounded-[18px] border border-border bg-surface p-4 min-[641px]:p-8">
      <div role="status" className="flex flex-col items-start gap-3">
        <span
          aria-hidden="true"
          className="flex h-11 w-11 items-center justify-center rounded-full bg-panel text-muted"
        >
          <svg
            width="20"
            height="20"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            strokeWidth="2.2"
            strokeLinecap="round"
            strokeLinejoin="round"
          >
            {LOCK}
          </svg>
        </span>
        <h2 className="m-0 font-display text-[18px] leading-[1.2] font-bold tracking-[-0.01em]">
          {cvText(locale, "notEnough.title")}
        </h2>
        <p className={`${NOTE} flex flex-wrap items-center gap-x-2`}>
          <FewerThanK locale={locale} k={k} />
          <span>{cvText(locale, "notEnough.body", { k: formatNumber(locale, k) })}</span>
        </p>
      </div>
    </div>
  );
}

function PrivacyNote({ locale, k }: { readonly locale: Locale; readonly k: number }): ReactElement {
  return (
    <div
      role="note"
      className="flex items-start gap-2.5 rounded-[14px] border border-border bg-panel px-4 py-3 text-[14px] leading-[1.6]"
    >
      <svg
        aria-hidden="true"
        width="18"
        height="18"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth="2"
        strokeLinecap="round"
        className="mt-0.5 flex-none text-muted"
      >
        {LOCK}
      </svg>
      <span>
        <strong>{cvText(locale, "note.lead")}</strong> {cvText(locale, "note.body", { k: formatNumber(locale, k) })}
      </span>
    </div>
  );
}

function Tile({
  eyebrow,
  value,
  change,
  note,
}: {
  readonly eyebrow: string;
  readonly value: ReactNode;
  readonly change: ReactNode;
  readonly note: string;
}): ReactElement {
  return (
    <UsageCard grow="flex-[1_1_200px]">
      <Eyebrow>{eyebrow}</Eyebrow>
      <div className="flex flex-wrap items-baseline gap-2">
        {value}
        {change}
      </div>
      <p className={NOTE}>{note}</p>
    </UsageCard>
  );
}

function Tiles({ locale, data }: { readonly locale: Locale; readonly data: CVStatistics }): ReactElement {
  const { current, previous } = data;
  const rate = (r: number | undefined): ReactNode => <Big>{r === undefined ? "—" : pct(locale, r)}</Big>;
  return (
    <div className="flex flex-wrap gap-3">
      <Tile
        eyebrow={cvText(locale, "tiles.people")}
        value={<BigCell locale={locale} cell={peopleCell(data.consenting_users, data.min_group)} />}
        change={
          <ChangeChip locale={locale} change={ratioChange(data.consenting_users, data.previous_consenting_users)} />
        }
        note={cvText(locale, "tiles.peopleNote", { users: formatNumber(locale, data.users) })}
      />
      <Tile
        eyebrow={cvText(locale, "tiles.applied")}
        value={<BigCell locale={locale} cell={current.applied} />}
        change={<ChangeChip locale={locale} change={ratioChange(current.applied, previous.applied)} />}
        note={cvText(locale, "tiles.appliedNote")}
      />
      <Tile
        eyebrow={cvText(locale, "tiles.interview")}
        value={rate(current.interview_rate)}
        change={
          <ChangeChip
            locale={locale}
            unit="pts"
            change={pointsChange(scaled(current.interview_rate), scaled(previous.interview_rate))}
          />
        }
        note={cvText(locale, "tiles.interviewNote")}
      />
      <Tile
        eyebrow={cvText(locale, "tiles.offer")}
        value={rate(current.offer_rate)}
        change={
          <ChangeChip
            locale={locale}
            unit="pts"
            change={pointsChange(scaled(current.offer_rate), scaled(previous.offer_rate))}
          />
        }
        note={cvText(locale, "tiles.offerNote")}
      />
    </div>
  );
}

/** A rate (0..1) in points of percent for the change chips; undefined stays missing. */
const scaled = (rate: number | undefined): number | undefined => (rate === undefined ? undefined : rate * 100);

function FunnelRow({ locale, step }: { readonly locale: Locale; readonly step: FunnelStep }): ReactElement {
  return (
    <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-[14px]">
      <span className="flex-[0_0_110px] font-medium">{cvText(locale, `results.${step.key}`)}</span>
      <div className="h-[22px] flex-[1_1_200px] rounded-md bg-panel">
        <div className="h-[22px] rounded-md bg-accent" style={{ width: `${String(Math.round(step.bar * 100))}%` }} />
      </div>
      <span className="flex-[0_0_160px] text-right whitespace-nowrap max-[640px]:flex-[1_1_100%] max-[640px]:pl-[122px] max-[640px]:text-left">
        {isHidden(step.cell) ? (
          <FewerThanK locale={locale} k={step.cell.lt} />
        ) : (
          <>
            <strong>{formatNumber(locale, step.cell)}</strong>{" "}
            <span className="text-[13px] text-muted">
              {step.share === null ? "" : cvText(locale, "results.ofApplied", { pct: pct(locale, step.share) })}
            </span>
          </>
        )}
      </span>
    </div>
  );
}

function ResultsCard({ locale, data }: { readonly locale: Locale; readonly data: CVStatistics }): ReactElement {
  return (
    <UsageCard grow="flex-[1_1_100%]" testId="usage-cv-results">
      <CardHead
        title={cvText(locale, "results.title")}
        aside={<p className={NOTE}>{cvText(locale, "results.subtitle")}</p>}
      />
      <div className="flex flex-col gap-2.5">
        {funnelSteps(data.current).map((step) => (
          <FunnelRow key={step.key} locale={locale} step={step} />
        ))}
      </div>
    </UsageCard>
  );
}

function RateBar({
  locale,
  label,
  rate,
  bar,
  muted = false,
}: {
  readonly locale: Locale;
  readonly label: string;
  readonly rate: number | undefined;
  /** The bar's width in percent: the rate scaled to the largest in its pair. */
  readonly bar: number;
  readonly muted?: boolean;
}): ReactElement {
  return (
    <div className="flex items-center gap-2 text-[13px]">
      <span className="flex-[0_0_84px] text-muted">{label}</span>
      <div className="h-3.5 flex-[1_1_auto] rounded-[4px] bg-panel">
        <div
          className={`h-3.5 rounded-[4px] ${muted ? "bg-muted" : "bg-accent"}`}
          style={{ width: `${String(bar)}%` }}
        />
      </div>
      <span className="flex-[0_0_48px] text-right font-semibold">{rate === undefined ? "—" : pct(locale, rate)}</span>
    </div>
  );
}

function BarGroup({
  locale,
  title,
  tailored,
  untailored,
}: {
  readonly locale: Locale;
  readonly title: string;
  readonly tailored: number | undefined;
  readonly untailored: number | undefined;
}): ReactElement {
  const [tailoredBar = 0, untailoredBar = 0] = scaleToLargest([tailored, untailored]);
  return (
    <div className="flex flex-col gap-1.5">
      <span className="text-[13px] font-semibold">{title}</span>
      <RateBar locale={locale} label={cvText(locale, "tailored.tailored")} rate={tailored} bar={tailoredBar} />
      <RateBar
        locale={locale}
        label={cvText(locale, "tailored.untailored")}
        rate={untailored}
        bar={untailoredBar}
        muted
      />
    </div>
  );
}

function TailoredCard({ locale, data }: { readonly locale: Locale; readonly data: CVStatistics }): ReactElement {
  const { tailored, not_tailored: untailored } = data;
  return (
    <UsageCard grow="flex-[1_1_100%]" testId="usage-cv-tailored">
      <CardHead
        title={cvText(locale, "tailored.title")}
        aside={<p className={NOTE}>{cvText(locale, "tailored.subtitle")}</p>}
      />
      <div className="grid grid-cols-[repeat(auto-fit,minmax(min(100%,260px),1fr))] gap-x-8 gap-y-4">
        <BarGroup
          locale={locale}
          title={cvText(locale, "cols.interview")}
          tailored={tailored.interview_rate}
          untailored={untailored.interview_rate}
        />
        <BarGroup
          locale={locale}
          title={cvText(locale, "cols.offer")}
          tailored={tailored.offer_rate}
          untailored={untailored.offer_rate}
        />
      </div>
      <TailoredTable locale={locale} tailored={tailored} untailored={untailored} />
    </UsageCard>
  );
}

export function CvTab({ locale, data }: { readonly locale: Locale; readonly data: CVStatistics }): ReactElement {
  const k = data.min_group;
  return (
    <div className="flex flex-col gap-5">
      <HeaderLine locale={locale} data={data} />
      {notEnoughPeople(data) ? (
        <NotEnough locale={locale} k={k} />
      ) : (
        <>
          <PrivacyNote locale={locale} k={k} />
          <Tiles locale={locale} data={data} />
          <div className="flex flex-wrap gap-4">
            <ResultsCard locale={locale} data={data} />
          </div>
          <div className="flex flex-wrap gap-4">
            <TailoredCard locale={locale} data={data} />
          </div>
          <SkillsCard locale={locale} rows={data.by_skill} overall={data.current.interview_rate} />
          <RolesCard locale={locale} rows={data.by_role_seniority} />
          <CvFooter locale={locale} k={k} />
        </>
      )}
    </div>
  );
}
