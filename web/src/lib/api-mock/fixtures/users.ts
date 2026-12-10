import { at, jobRecords } from "@/lib/api-mock/fixtures/jobs";
import type { MockRole } from "@/lib/api-mock/role";
import type { components } from "@/types/api";

type Session = components["schemas"]["Session"];
type Profile = components["schemas"]["profile.v1"];
type Preferences = components["schemas"]["Preferences"];
type PersonalToken = components["schemas"]["PersonalToken"];
type ApplicationStatus = components["schemas"]["ApplicationStatus"];

export type { MockRole } from "@/lib/api-mock/role";

/** Seeded local-dev sessions (T027), mirroring the backend's `AUTH_MODE=dev` seed users. */
export const SESSIONS: Record<MockRole, Omit<Session, "onboarding">> = {
  user: {
    id: "00000000-0000-4000-8000-000000000101",
    email: "ana.sample@example.test",
    role: "user",
    status: "active",
    locale: "en",
    theme: "system",
  },
  admin: {
    id: "00000000-0000-4000-8000-000000000102",
    email: "admin.sample@example.test",
    role: "admin",
    status: "active",
    locale: "en",
    theme: "system",
  },
};

// `$defs` is required by the generated `profile.v1` type (it mirrors the
// JSON Schema's own `$defs` block); every nested shape's own required
// fields (only `language.code`/`language.level`) are filled with
// placeholders since no profile needs more than one shape to compile.
const EMPTY_DEFS: Profile["$defs"] = {
  skill: {},
  language: { code: "en", level: "A1" },
  leadership: {},
};

const PROFILE_SCHEMA = "profile.v1" as const;

/** The complete profile a finished onboarding leaves (T028). */
export const USER_PROFILE: Profile = {
  schema: PROFILE_SCHEMA,
  role_families: ["engineering"],
  target_titles: ["Backend Engineer", "Platform Engineer"],
  seniority: "mid",
  years_experience: 4,
  skills: [
    { name: "Go", years: 3, level: "advanced" },
    { name: "PostgreSQL", years: 4, level: "advanced" },
  ],
  languages: [
    { code: "en", level: "C1" },
    { code: "es", level: "native" },
  ],
  location: { country: "CO", city: "Bogotá" },
  work_modes: ["remote", "hybrid"],
  employment_types: ["employee"],
  min_salary: { amount: 3000, currency: "USD", period: "month", basis: "gross" },
  exclude_keywords: ["sales"],
  $defs: EMPTY_DEFS,
};

/** The empty profile onboarding starts from (T028): only the required constant and `$defs`. */
export const EMPTY_PROFILE: Profile = {
  schema: PROFILE_SCHEMA,
  $defs: EMPTY_DEFS,
};

/**
 * Onboarding step 1 saved and nothing else: titles, skills and languages, no location and no work modes. The profile
 * the mock's "profile saved" admin seed starts with, so "profile saved, preferences missing" can be reached.
 */
export const STEP_ONE_PROFILE: Profile = {
  schema: PROFILE_SCHEMA,
  target_titles: USER_PROFILE.target_titles ?? [],
  skills: USER_PROFILE.skills ?? [],
  languages: USER_PROFILE.languages ?? [],
  $defs: EMPTY_DEFS,
};

export const USER_PREFERENCES: Preferences = {
  target_titles: ["Backend Engineer", "Platform Engineer"],
  target_role_families: ["engineering"],
  seniority: "mid",
  skills: ["Go", "PostgreSQL"],
  country: "CO",
  work_modes: ["remote", "hybrid"],
  min_salary: { amount: 3000, currency: "USD" },
  languages: ["en", "es"],
  domains: ["fintech"],
  excluded_keywords: ["sales"],
};

export const EMPTY_PREFERENCES: Preferences = {};

/** One token never used, one used recently (T027 edge case). */
export const USER_TOKENS: PersonalToken[] = [
  {
    id: "00000000-0000-4000-8000-000000000201",
    name: "Laptop (never used)",
    created_at: "2026-10-01T09:00:00.000Z",
    last_used_at: null,
  },
  {
    id: "00000000-0000-4000-8000-000000000202",
    name: "CI pipeline",
    created_at: "2026-09-15T09:00:00.000Z",
    last_used_at: "2026-11-28T14:32:00.000Z",
  },
];

/** The seeded discarded job carries a reason, so its chip reads "Discarded: Salary too low". */
export const USER_INITIAL_DISCARD_REASONS: [string, string][] = [[at(jobRecords, 8).job.id, "salary"]];

/** Applications in all five statuses, including two closed (T028). */
export const USER_INITIAL_STATUSES: [string, ApplicationStatus][] = [
  [at(jobRecords, 3).job.id, "saved"],
  [at(jobRecords, 4).job.id, "applied"],
  [at(jobRecords, 5).job.id, "interview"],
  [at(jobRecords, 6).job.id, "offer"],
  [at(jobRecords, 7).job.id, "rejected"],
  [at(jobRecords, 8).job.id, "discarded"],
];
