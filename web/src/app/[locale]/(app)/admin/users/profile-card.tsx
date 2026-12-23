"use client";

import { type ReactElement, useId } from "react";

import { countryOptions } from "@/components/app/forms/onboarding-options";
import { PAGE_SECONDARY_BUTTON } from "@/components/ui/button-classes";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import type { AdminUserProfile, AdminUserRow } from "@/lib/queries/admin";

import { CARD, H2 } from "../admin-card";
import { ReasonDialog } from "./reason-dialog";
import type { OpenedProfile, ProfileFlow } from "./use-profile-flow";

type Profile = NonNullable<AdminUserProfile["profile"]>;
type Fields = readonly (readonly [label: string, value: string])[];

const H3 = "m-0 font-display text-[16px] leading-[1.2] font-bold text-text";

function join(values: readonly string[] | undefined): string {
  return values?.join(", ") ?? "";
}

/** The Profile page's own label for a closed-list value, or the value itself when the page has none. */
function known(labels: Record<string, string>, value: string | undefined): string {
  if (value === undefined) return "";
  return new Map(Object.entries(labels)).get(value) ?? value;
}

function cvFields(locale: Locale, p: Profile): Fields {
  const levels = {
    beginner: t(locale, "settings", "profile.fields.skills.levels.beginner"),
    intermediate: t(locale, "settings", "profile.fields.skills.levels.intermediate"),
    advanced: t(locale, "settings", "profile.fields.skills.levels.advanced"),
    expert: t(locale, "settings", "profile.fields.skills.levels.expert"),
  };
  const seniority = {
    junior: t(locale, "settings", "profile.fields.seniority.options.junior"),
    mid: t(locale, "settings", "profile.fields.seniority.options.mid"),
    senior: t(locale, "settings", "profile.fields.seniority.options.senior"),
    lead: t(locale, "settings", "profile.fields.seniority.options.lead"),
    staff: t(locale, "settings", "profile.fields.seniority.options.staff"),
    principal: t(locale, "settings", "profile.fields.seniority.options.principal"),
  };
  const skills = (p.skills ?? []).map((s) =>
    s.level ? `${s.name ?? ""} (${known(levels, s.level)})` : (s.name ?? ""),
  );
  const lead = p.leadership;
  const leadership = [
    lead?.people_managed === undefined
      ? ""
      : `${t(locale, "settings", "profile.fields.leadership.peopleManagedLabel")}: ${String(lead.people_managed)}`,
    lead?.years === undefined
      ? ""
      : `${t(locale, "settings", "profile.fields.leadership.yearsLabel")}: ${String(lead.years)}`,
  ].filter(Boolean);
  const languages = (p.languages ?? []).map((l) => `${l.code.toUpperCase()} (${l.level})`);
  return [
    [t(locale, "settings", "profile.fields.targetTitles.label"), join(p.target_titles)],
    [t(locale, "settings", "profile.fields.seniority.label"), known(seniority, p.seniority)],
    [t(locale, "settings", "profile.fields.yearsExperience.label"), p.years_experience?.toString() ?? ""],
    [t(locale, "settings", "profile.fields.skills.heading"), join(skills)],
    [t(locale, "settings", "profile.fields.leadership.heading"), join(leadership)],
    [t(locale, "settings", "profile.fields.domains.label"), join(p.domains)],
    [t(locale, "settings", "profile.fields.languages.heading"), join(languages)],
  ];
}

function salary(locale: Locale, p: Profile): string {
  const s = p.min_salary;
  if (s?.amount === undefined || s.currency === undefined) return "";
  const periods = {
    month: t(locale, "settings", "profile.fields.minSalary.periods.month"),
    year: t(locale, "settings", "profile.fields.minSalary.periods.year"),
    hour: t(locale, "settings", "profile.fields.minSalary.periods.hour"),
  };
  const bases = {
    gross: t(locale, "settings", "profile.fields.minSalary.bases.gross"),
    net: t(locale, "settings", "profile.fields.minSalary.bases.net"),
  };
  return [`${String(s.amount)} ${s.currency}`, known(periods, s.period), known(bases, s.basis)]
    .filter(Boolean)
    .join(" · ");
}

function prefFields(locale: Locale, p: Profile): Fields {
  const modes = {
    remote: t(locale, "settings", "profile.fields.workModes.remote"),
    hybrid: t(locale, "settings", "profile.fields.workModes.hybrid"),
    onsite: t(locale, "settings", "profile.fields.workModes.onsite"),
  };
  const kinds = {
    employee: t(locale, "settings", "profile.fields.employmentTypes.employee"),
    contractor: t(locale, "settings", "profile.fields.employmentTypes.contractor"),
  };
  // The Profile page's own country names (its select's source), for every country profile.v1 allows.
  const countries = Object.fromEntries(countryOptions(locale).map((o) => [o.code, o.label]));
  const shown = p.include_no_salary !== false;
  return [
    [t(locale, "settings", "profile.fields.country.label"), known(countries, p.location?.country)],
    [t(locale, "settings", "profile.fields.city.label"), p.location?.city ?? ""],
    [t(locale, "settings", "profile.fields.workModes.heading"), join((p.work_modes ?? []).map((m) => known(modes, m)))],
    [
      t(locale, "settings", "profile.fields.employmentTypes.heading"),
      join((p.employment_types ?? []).map((k) => known(kinds, k))),
    ],
    [t(locale, "settings", "profile.fields.minSalary.heading"), salary(locale, p)],
    [t(locale, "settings", "profile.fields.excludeKeywords.label"), join(p.exclude_keywords)],
    [
      t(locale, "admin", "users.profile.noSalary"),
      t(locale, "admin", shown ? "users.profile.shown" : "users.profile.hidden"),
    ],
  ];
}

/** A section: its heading and a definition list; every value is React text (never markup) and "—" when empty. */
function Section({
  locale,
  heading,
  fields,
}: {
  readonly locale: Locale;
  readonly heading: string;
  readonly fields: Fields;
}): ReactElement {
  return (
    <section className="flex flex-col gap-2.5">
      <h3 className={H3}>{heading}</h3>
      <dl className="m-0 grid grid-cols-1 gap-x-4 gap-y-2 text-[14px] leading-[1.6] min-[641px]:grid-cols-[220px_1fr]">
        {fields.map(([label, value]) => (
          <div key={label} className="contents">
            <dt className="font-semibold text-muted">{label}</dt>
            <dd className="m-0 min-w-0 break-words text-text">
              {value === "" ? t(locale, "admin", "users.none") : value}
            </dd>
          </div>
        ))}
      </dl>
    </section>
  );
}

/**
 * The read-only support view of a profile (F11). No render shows it, so it is built from the design system: a
 * `.tl-card` under the User actions card, the 18 px `h2`, the Profile page's two section headings and field labels,
 * values as text. No inputs and no save. Close returns focus to the Open profile button.
 */
export function ProfileCard({
  locale,
  opened,
  onClose,
}: {
  readonly locale: Locale;
  readonly opened: OpenedProfile;
  readonly onClose: () => void;
}): ReactElement {
  const titleId = useId();
  const { profile, row } = opened;
  return (
    <section aria-labelledby={titleId} className={CARD}>
      <div className="flex flex-col gap-4">
        <div className="flex flex-col gap-2.5">
          <h2 id={titleId} className={`${H2} break-all`}>
            {t(locale, "admin", "users.profile.title", { email: row.email })}
          </h2>
          <p className="m-0 text-[14px] leading-[1.6] text-muted">{t(locale, "admin", "users.profile.notice")}</p>
        </div>
        {profile === null ? (
          <p role="status" className="m-0 text-[14px] leading-[1.6] text-text">
            {t(locale, "admin", "users.profile.empty")}
          </p>
        ) : (
          <>
            <Section
              locale={locale}
              heading={t(locale, "admin", "users.profile.cvHeading")}
              fields={cvFields(locale, profile)}
            />
            <Section
              locale={locale}
              heading={t(locale, "settings", "profile.sections.preferences.heading")}
              fields={prefFields(locale, profile)}
            />
          </>
        )}
        <div>
          <button type="button" onClick={onClose} className={PAGE_SECONDARY_BUTTON}>
            {t(locale, "admin", "users.profile.close")}
          </button>
        </div>
      </div>
    </section>
  );
}

/**
 * The Open profile flow's two parts in one place, so the page grows by one line: the reason dialog while a reason is
 * being asked, and the card while a profile is open for the picked user (and only while that row is still listed).
 */
export function ProfileSection({
  locale,
  flow,
  rows,
  selectedId,
  failureMessage,
  returnFocusTo,
}: {
  readonly locale: Locale;
  readonly flow: ProfileFlow;
  readonly rows: readonly AdminUserRow[] | undefined;
  readonly selectedId: string | undefined;
  readonly failureMessage: (code: string | undefined) => string | undefined;
  readonly returnFocusTo: (trigger: HTMLElement | null) => HTMLElement | null;
}): ReactElement {
  const { target, opened } = flow;
  const visible = opened?.row.id === selectedId && rows?.some((r) => r.id === selectedId) === true;
  return (
    <>
      {opened && visible && (
        <ProfileCard
          locale={locale}
          opened={opened}
          onClose={() => {
            flow.close();
            returnFocusTo(opened.trigger)?.focus();
          }}
        />
      )}
      {target && (
        <ReasonDialog
          locale={locale}
          open
          email={target.row.email}
          action="openProfile"
          pending={flow.pending}
          error={failureMessage(flow.failure)}
          onSubmit={flow.confirm}
          onOpenChange={(open) => {
            if (!open) flow.close();
          }}
          returnTo={() => returnFocusTo(target.trigger)}
        />
      )}
    </>
  );
}
