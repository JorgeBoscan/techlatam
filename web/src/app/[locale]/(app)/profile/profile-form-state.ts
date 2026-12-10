import { isServedCountry } from "@/components/app/forms/onboarding-options";
import periodSynonyms from "@/lib/salary-periods.json";
import type { components } from "@/types/api";

type Profile = components["schemas"]["profile.v1"];
type Preferences = components["schemas"]["Preferences"];

/**
 * `$defs` is required on the generated `profile.v1` type — it mirrors
 * the JSON Schema's own `$defs` block rather than carrying real data
 * (same quirk `api-mock/fixtures/users.ts`'s `EMPTY_DEFS` documents and
 * works around).
 */
const PROFILE_DEFS: Profile["$defs"] = {
  skill: {},
  language: { code: "en", level: "A1" },
  leadership: {},
};

export interface SkillRow {
  name: string;
  years: number | undefined;
  level: string;
}

export interface LanguageRow {
  code: string;
  level: components["schemas"]["profile.v1"]["$defs"]["language"]["level"];
}

/**
 * The form's own shape — not `profile.v1` and not `Preferences`, because
 * neither matches what one editable screen needs on its own (see this
 * file's module comment at the bottom for the contract overlap this
 * works around). One piece of state, mapped to both request bodies on
 * save, so the two can never show the user two different values for the
 * same thing.
 */
export interface ProfileFormState {
  targetTitles: string[];
  seniority: string;
  yearsExperience: number | undefined;
  skills: SkillRow[];
  languages: LanguageRow[];
  domains: string[];
  peopleManaged: number | undefined;
  leadershipYears: number | undefined;
  country: string;
  city: string;
  workModes: string[];
  employmentTypes: ("employee" | "contractor")[];
  salaryAmount: number | undefined;
  salaryCurrency: string;
  salaryPeriod: string;
  salaryBasis: "gross" | "net";
  excludeKeywords: string[];
  /** `include_no_salary` (Preferences and profile.v1): absent means on when reading, but always sent when saving. */
  includeNoSalary: boolean;
}

export function emptyFormState(): ProfileFormState {
  return {
    targetTitles: [],
    seniority: "",
    yearsExperience: undefined,
    skills: [],
    languages: [],
    domains: [],
    peopleManaged: undefined,
    leadershipYears: undefined,
    country: "",
    city: "",
    workModes: [],
    employmentTypes: [],
    salaryAmount: undefined,
    salaryCurrency: "USD",
    salaryPeriod: "month",
    salaryBasis: "gross",
    excludeKeywords: [],
    includeNoSalary: true,
  };
}

/** `a ?? b ?? fallback`, as a function call rather than inline `??` chains — keeps the callers' own cyclomatic complexity flat as fields are added. */
function orValue<T>(a: T | undefined, b: T | undefined, fallback: T): T {
  if (a !== undefined) return a;
  if (b !== undefined) return b;
  return fallback;
}

function mapSkills(profile: Profile): SkillRow[] {
  return (profile.skills ?? []).map((skill) => ({
    name: skill.name ?? "",
    years: skill.years,
    level: skill.level ?? "",
  }));
}

function mapLanguages(profile: Profile): LanguageRow[] {
  return (profile.languages ?? []).map((language) => ({ code: language.code, level: language.level }));
}

function mapLeadership(profile: Profile): Pick<ProfileFormState, "peopleManaged" | "leadershipYears"> {
  return { peopleManaged: profile.leadership?.people_managed, leadershipYears: profile.leadership?.years };
}

function mapLocation(profile: Profile, preferences: Preferences): Pick<ProfileFormState, "country" | "city"> {
  return { country: profile.location?.country ?? preferences.country ?? "", city: profile.location?.city ?? "" };
}

/** Trimmed, lowercase, single spaces: the first step of the server's canonical forms (profile.canonSpace). */
function lowerValue(value: string): string {
  return value.trim().toLowerCase().replace(/\s+/g, " ");
}

/** A stored seniority as the select spells it, as the server does (profile.CanonicalSeniority): "Lead / Staff" is staff. */
function seniorityValue(value: string): string {
  const v = lowerValue(value).replace(/ ?\/ ?/g, "/");
  return v === "lead/staff" || v === "staff/lead" ? "staff" : v;
}

/** A stored period as the select spells it, through the server's synonyms (profile.CanonicalPeriod). */
function periodValue(value: string): string {
  const v = lowerValue(value);
  const entry = Object.entries(periodSynonyms as Record<string, string[]>).find(([, synonyms]) => synonyms.includes(v));
  return entry ? entry[0] : v;
}

function mapSalary(
  profile: Profile,
  preferences: Preferences,
): Pick<ProfileFormState, "salaryAmount" | "salaryCurrency" | "salaryPeriod" | "salaryBasis"> {
  return {
    salaryAmount: orValue(profile.min_salary?.amount, preferences.min_salary?.amount, undefined),
    salaryCurrency: orValue(profile.min_salary?.currency, preferences.min_salary?.currency, "USD"),
    salaryPeriod: periodValue(orValue(profile.min_salary?.period, undefined, "month")),
    salaryBasis: orValue(profile.min_salary?.basis, undefined, "gross"),
  };
}

/** Builds form state from whatever the server holds — `profile.v1` first, `Preferences` filling anything it left blank. */
export function fromServerData(profile: Profile, preferences: Preferences): ProfileFormState {
  return {
    ...emptyFormState(),
    targetTitles: orValue(profile.target_titles, preferences.target_titles, []),
    seniority: seniorityValue(orValue(profile.seniority, preferences.seniority, "")),
    yearsExperience: profile.years_experience,
    skills: mapSkills(profile),
    languages: mapLanguages(profile),
    domains: orValue(profile.domains, preferences.domains, []),
    ...mapLeadership(profile),
    ...mapLocation(profile, preferences),
    workModes: orValue(profile.work_modes, preferences.work_modes, []),
    employmentTypes: orValue(profile.employment_types, undefined, []),
    ...mapSalary(profile, preferences),
    excludeKeywords: orValue(profile.exclude_keywords, preferences.excluded_keywords, []),
    includeNoSalary: orValue(profile.include_no_salary, preferences.include_no_salary, true),
  };
}

function hasSalary(state: Pick<ProfileFormState, "salaryAmount">): boolean {
  return state.salaryAmount !== undefined;
}

/**
 * `exactOptionalPropertyTypes` (strict `tsconfig.json`) treats `key:
 * undefined` as different from the key being absent, so an empty field
 * is omitted entirely below rather than written as `undefined` — the
 * same distinction `me.ts`'s own types already assume.
 */
function skillToApi(skill: SkillRow): components["schemas"]["skill"] {
  return {
    ...(skill.name && { name: skill.name }),
    ...(skill.years !== undefined && { years: skill.years }),
    ...(skill.level && { level: skill.level }),
  };
}

function leadershipToApi(state: ProfileFormState): Pick<Profile, "leadership"> {
  if (state.peopleManaged === undefined && state.leadershipYears === undefined) return {};
  return {
    leadership: {
      ...(state.peopleManaged !== undefined && { people_managed: state.peopleManaged }),
      ...(state.leadershipYears !== undefined && { years: state.leadershipYears }),
    },
  };
}

// A stored country outside the served list shows as "Choose a country" in the select, so it is not sent back either.
function locationToApi(state: Pick<ProfileFormState, "country" | "city">): Pick<Profile, "location"> {
  const country = isServedCountry(state.country) ? state.country : undefined;
  if (!country && !state.city) return {};
  return {
    location: {
      ...(country && { country }),
      ...(state.city && { city: state.city }),
    },
  };
}

function minSalaryToApi(
  state: Pick<ProfileFormState, "salaryAmount" | "salaryCurrency" | "salaryPeriod" | "salaryBasis">,
): Pick<Profile, "min_salary"> {
  if (state.salaryAmount === undefined) return {};
  return {
    min_salary: {
      amount: state.salaryAmount,
      currency: state.salaryCurrency,
      period: state.salaryPeriod,
      basis: state.salaryBasis,
    },
  };
}

export function toProfileBody(state: ProfileFormState): Profile {
  return {
    schema: "profile.v1",
    target_titles: state.targetTitles,
    ...(state.seniority && { seniority: state.seniority }),
    ...(state.yearsExperience !== undefined && { years_experience: state.yearsExperience }),
    skills: state.skills.map(skillToApi),
    ...leadershipToApi(state),
    domains: state.domains,
    languages: state.languages,
    ...locationToApi(state),
    work_modes: state.workModes,
    employment_types: state.employmentTypes,
    ...minSalaryToApi(state),
    exclude_keywords: state.excludeKeywords,
    include_no_salary: state.includeNoSalary,
    $defs: PROFILE_DEFS,
  };
}

export function toPreferencesBody(state: ProfileFormState): Preferences {
  return {
    target_titles: state.targetTitles,
    ...(state.seniority && { seniority: state.seniority }),
    skills: state.skills.map((skill) => skill.name).filter(Boolean),
    ...(state.country && { country: state.country }),
    work_modes: state.workModes,
    min_salary: hasSalary(state) ? { amount: state.salaryAmount ?? 0, currency: state.salaryCurrency } : null,
    languages: state.languages.map((language) => language.code),
    domains: state.domains,
    excluded_keywords: state.excludeKeywords,
    // Always sent: the server merges, so an absent field would keep a stored false.
    include_no_salary: state.includeNoSalary,
  };
}

type PreferenceHalf = Pick<
  ProfileFormState,
  | "country"
  | "city"
  | "workModes"
  | "employmentTypes"
  | "salaryAmount"
  | "salaryCurrency"
  | "salaryPeriod"
  | "salaryBasis"
  | "excludeKeywords"
  | "includeNoSalary"
>;

/**
 * Onboarding step 2's save: the preference half of `profile.v1` (location, work modes, employment types, minimum
 * salary with its period and basis, exclusions) laid over the profile the account already holds, leaving the CV
 * half untouched.
 */
export function withPreferenceHalf(profile: Profile, state: PreferenceHalf): Profile {
  const next: Profile = {
    ...profile,
    work_modes: state.workModes,
    employment_types: state.employmentTypes,
    exclude_keywords: state.excludeKeywords,
    include_no_salary: state.includeNoSalary,
    ...locationToApi(state),
    ...minSalaryToApi(state),
  };
  if (!state.country && !state.city) delete next.location;
  if (state.salaryAmount === undefined) delete next.min_salary;
  return next;
}

/** Step 2's save to `Preferences`: the fields the step edits laid over what the account already holds. */
export function withPreferenceFields(existing: Preferences, state: PreferenceHalf): Preferences {
  const next: Preferences = {
    ...existing,
    work_modes: state.workModes,
    excluded_keywords: state.excludeKeywords,
    min_salary: hasSalary(state) ? { amount: state.salaryAmount ?? 0, currency: state.salaryCurrency } : null,
  };
  if (state.country) next.country = state.country;
  else delete next.country;
  next.include_no_salary = state.includeNoSalary;
  return next;
}

/** An empty `profile.v1`, for an account that has not saved one. */
export function emptyProfile(): Profile {
  return { schema: "profile.v1", $defs: PROFILE_DEFS };
}

const DRAFT_KEY = "tl.profileDraft";

/**
 * Unsaved-changes handling (T093 edge case), chosen and stated here rather than a navigation warning: drafts persist
 * to `sessionStorage` on every change (this tab only, gone when it closes) and are discarded on a successful save.
 * A draft is the user's unsaved profile, so it never goes to `localStorage`, which every tab and later visit (on a
 * shared computer, the next person) can read. No `window.confirm`/`beforeunload` prompt: both are browser-level
 * dialogs, forbidden in this environment's guidance the same way the delete-account confirmation forbids
 * `window.confirm()`, and `beforeunload`'s native prompt is no more stylable or translatable than `confirm()` is.
 */
/** Removes the pre-sessionStorage copy (`localStorage`). The session provider calls it once at app start. */
export function dropLegacyDraft(): void {
  try {
    window.localStorage.removeItem(DRAFT_KEY);
  } catch {
    // Storage unavailable: nothing was kept there.
  }
}

export function readDraft(): ProfileFormState | undefined {
  dropLegacyDraft();
  try {
    const raw = window.sessionStorage.getItem(DRAFT_KEY);
    return raw ? (JSON.parse(raw) as ProfileFormState) : undefined;
  } catch {
    return undefined;
  }
}

export function writeDraft(state: ProfileFormState): void {
  try {
    window.sessionStorage.setItem(DRAFT_KEY, JSON.stringify(state));
  } catch {
    // Storage unavailable: the draft simply isn't persisted this session.
  }
}

/** Empties the draft. Sign-out calls it (WP15) so the next person on this tab never sees it. */
export function clearProfileDraft(): void {
  dropLegacyDraft();
  try {
    window.sessionStorage.removeItem(DRAFT_KEY);
  } catch {
    // Nothing to clean up if storage was never written.
  }
}

// Contract overlap, recorded here and in this WP's handover note rather
// than guessed around silently: `profile.v1` (richer — skills with
// level/years, languages with CEFR level, leadership) and `Preferences`
// (simpler — skills/languages as plain strings) describe almost the
// same conceptual data at two fidelities, with no field unique to
// `Preferences` that `profile.v1` doesn't already cover more richly.
// Showing the user two separate sets of inputs for the same thing would
// violate this mission's own "one value, two entry points, never two
// states" rule (applied elsewhere to locale/theme) — so this page shows
// ONE set of fields, backed by `profile.v1`'s shape, and derives a
// `Preferences` body from the same state on save so both
// `useUpdateProfile` and `useUpdatePreferences` (as the WP prompt
// requires) are actually exercised, never two independently-editable
// copies of one fact.
