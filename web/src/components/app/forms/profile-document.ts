import type { components } from "@/types/api";

import { COUNTRY_OPTIONS } from "./onboarding-options";
import { missingPointers, overlayPaste, pointerField } from "./required-profile";

export type Profile = components["schemas"]["profile.v1"];

/** The one literal every validated/built document's `schema` field carries. */
const PROFILE_SCHEMA = "profile.v1" as const;

/**
 * Bounds mirrored from `schemas/profile.v1.json` (the validation target)
 * and `api/openapi.yaml`'s `Preferences`. They are duplicated here
 * because nothing generates constants from either document — only types
 * — and the UI has to surface a cap *before* the API rejects the input
 * (T066). If a bound changes in the contract it must change here too;
 * named in this work package's handover note as a real gap.
 */
export const PROFILE_BOUNDS = {
  role_families: { maxItems: 10, maxLength: 100 },
  target_titles: { maxItems: 20, maxLength: 200 },
  seniority: { maxLength: 50 },
  skills: { maxItems: 50, maxLength: 100 },
  languages: { maxItems: 10 },
  domains: { maxItems: 20, maxLength: 100 },
  work_modes: { maxItems: 5, maxLength: 30 },
  employment_types: { maxItems: 5 },
  exclude_keywords: { maxItems: 30, maxLength: 100 },
  years_experience: { min: 0, max: 60 },
} as const;

export const PREFERENCE_BOUNDS = {
  target_titles: { maxItems: 20, maxLength: 200 },
  skills: { maxItems: 50, maxLength: 100 },
  languages: { maxItems: 10, maxLength: 2 },
  domains: { maxItems: 20, maxLength: 100 },
  excluded_keywords: { maxItems: 30, maxLength: 100 },
  work_modes: { maxItems: 5, maxLength: 30 },
  min_salary: { min: 0, max: 10_000_000 },
  city: { maxLength: 100 },
} as const;

/**
 * The paste is capped before it is parsed (T065 edge case): a multi-
 * megabyte paste must say so rather than freeze the tab. The textarea
 * also carries `maxLength`, so the native control refuses the excess
 * first — this is the belt to that braces, for a programmatic value.
 */
export const MAX_PASTE_CHARS = 20_000;

export const CEFR_LEVELS = ["A1", "A2", "B1", "B2", "C1", "C2", "native"] as const;

/**
 * `$defs` is required by the *generated* `profile.v1` type, which turned
 * the JSON Schema's `$defs` keyword into a data property. It is not a
 * field of a profile: `schemas/profile.v1.json` requires only `schema`,
 * and its `additionalProperties: false` would reject a real document
 * carrying `$defs` as data. So it is filled with the placeholder shape
 * here and ignored on input (see `rootKeyIssue`), rather than asked of
 * the user.
 */
const PLACEHOLDER_DEFS: Profile["$defs"] = {
  skill: {},
  language: { code: "en", level: "A1" },
  leadership: {},
};

export type IssueCode =
  | "notJson"
  | "tooLarge"
  | "notObject"
  | "wrongSchema"
  | "forbiddenField"
  | "unknownField"
  | "notArray"
  | "notObjectValue"
  | "notText"
  | "notWholeNumber"
  | "notNumber"
  | "tooManyItems"
  | "tooLong"
  | "outOfRange"
  | "badCountry"
  | "badLanguageCode"
  | "badCurrency"
  | "badLevel"
  | "badEmploymentType"
  | "badBasis"
  | "serverRefused"
  | "serverRefusedRoot"
  | "missingLanguageField"
  | "missing";

export interface ProfileIssue {
  readonly code: IssueCode;
  /** The document field this is about, e.g. `languages[0].code`. Never a JSON Pointer or a schema message. */
  readonly field: string;
  readonly max?: number;
  readonly min?: number;
}

/**
 * Fields a profile must never carry: contact details, protected or
 * sensitive attributes, and the free-text fields where raw CV text
 * arrives (charter; `schemas/profile.v1.json`'s own description).
 * `profile.v1` already rejects every one of them as an unknown field —
 * this list exists so the *message* says why it was refused instead of
 * "not a field of a profile", because a user whose contact details were
 * silently dropped would reasonably think they had been stored.
 *
 * Checked at every object level, against keys the shape at that level
 * does not declare, so `skills[0].name` (a declared field) is unaffected.
 */
const FORBIDDEN_FIELDS = new Set([
  "about",
  "address",
  "age",
  "avatar",
  "birth_date",
  "birthdate",
  "citizenship",
  "contact",
  "cv",
  "cv_file",
  "cv_text",
  "date_of_birth",
  "disability",
  "email",
  "ethnicity",
  "first_name",
  "full_name",
  "gender",
  "github",
  "health",
  "last_name",
  "linkedin",
  "marital_status",
  "mobile",
  "name",
  "nationality",
  "notes",
  "phone",
  "phone_number",
  "photo",
  "picture",
  "political_affiliation",
  "postal_code",
  "race",
  "religion",
  "resume",
  "resume_text",
  "sex",
  "summary",
  "website",
  "whatsapp",
]);

type Validator = (value: unknown, field: string) => ProfileIssue[];

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function text(maxLength: number): Validator {
  return (value, field) => {
    if (typeof value !== "string") return [{ code: "notText", field }];
    if (value.length > maxLength) return [{ code: "tooLong", field, max: maxLength }];
    return [];
  };
}

function wholeNumber(min: number, max: number): Validator {
  return (value, field) => {
    if (typeof value !== "number" || !Number.isInteger(value)) return [{ code: "notWholeNumber", field }];
    if (value < min || value > max) return [{ code: "outOfRange", field, min, max }];
    return [];
  };
}

function decimal(min: number, max: number): Validator {
  return (value, field) => {
    if (typeof value !== "number" || !Number.isFinite(value)) return [{ code: "notNumber", field }];
    if (value < min || value > max) return [{ code: "outOfRange", field, min, max }];
    return [];
  };
}

function matching(code: IssueCode, pattern: RegExp): Validator {
  return (value, field) => {
    if (typeof value !== "string") return [{ code: "notText", field }];
    return pattern.test(value) ? [] : [{ code, field }];
  };
}

function oneOf(code: IssueCode, allowed: readonly string[]): Validator {
  return (value, field) => {
    if (typeof value !== "string") return [{ code: "notText", field }];
    return allowed.includes(value) ? [] : [{ code, field }];
  };
}

function list(maxItems: number, item: Validator): Validator {
  return (value, field) => {
    if (!Array.isArray(value)) return [{ code: "notArray", field }];
    if (value.length > maxItems) return [{ code: "tooManyItems", field, max: maxItems }];
    return value.flatMap((entry, index) => item(entry, `${field}[${String(index)}]`));
  };
}

function keyIssue(key: string, field: string): ProfileIssue {
  return { code: FORBIDDEN_FIELDS.has(key) ? "forbiddenField" : "unknownField", field };
}

interface RequiredKeys {
  readonly keys: readonly string[];
  /** The issue reported once if any of `keys` is absent. */
  readonly code: IssueCode;
}

function objectOf(shape: Readonly<Record<string, Validator>>, required?: RequiredKeys): Validator {
  return (value, field) => {
    if (!isRecord(value)) return [{ code: "notObjectValue", field }];
    const issues: ProfileIssue[] = [];
    if (required?.keys.some((key) => !(key in value))) {
      issues.push({ code: required.code, field });
    }
    for (const [key, entry] of Object.entries(value)) {
      // eslint-disable-next-line security/detect-object-injection -- guarded by the `Object.hasOwn` check immediately before this read.
      const validator = Object.hasOwn(shape, key) ? shape[key] : undefined;
      if (validator === undefined) {
        issues.push(keyIssue(key, `${field}.${key}`));
        continue;
      }
      issues.push(...validator(entry, `${field}.${key}`));
    }
    return issues;
  };
}

const SHAPE: Readonly<Record<string, Validator>> = {
  schema: (value, field) => (value === PROFILE_SCHEMA ? [] : [{ code: "wrongSchema", field }]),
  role_families: list(PROFILE_BOUNDS.role_families.maxItems, text(PROFILE_BOUNDS.role_families.maxLength)),
  target_titles: list(PROFILE_BOUNDS.target_titles.maxItems, text(PROFILE_BOUNDS.target_titles.maxLength)),
  seniority: text(PROFILE_BOUNDS.seniority.maxLength),
  years_experience: wholeNumber(PROFILE_BOUNDS.years_experience.min, PROFILE_BOUNDS.years_experience.max),
  skills: list(
    PROFILE_BOUNDS.skills.maxItems,
    objectOf({
      name: text(PROFILE_BOUNDS.skills.maxLength),
      years: wholeNumber(0, 60),
      level: text(30),
    }),
  ),
  leadership: objectOf({ people_managed: wholeNumber(0, 10_000), years: wholeNumber(0, 60) }),
  domains: list(PROFILE_BOUNDS.domains.maxItems, text(PROFILE_BOUNDS.domains.maxLength)),
  languages: list(
    PROFILE_BOUNDS.languages.maxItems,
    objectOf(
      { code: matching("badLanguageCode", /^[a-z]{2}$/), level: oneOf("badLevel", CEFR_LEVELS) },
      {
        keys: ["code", "level"],
        code: "missingLanguageField",
      },
    ),
  ),
  location: objectOf({ country: oneOf("badCountry", COUNTRY_OPTIONS), city: text(100) }),
  work_modes: list(PROFILE_BOUNDS.work_modes.maxItems, text(PROFILE_BOUNDS.work_modes.maxLength)),
  employment_types: list(
    PROFILE_BOUNDS.employment_types.maxItems,
    oneOf("badEmploymentType", ["employee", "contractor"]),
  ),
  min_salary: objectOf({
    amount: decimal(0, 10_000_000),
    currency: matching("badCurrency", /^[A-Z]{3}$/),
    period: text(20),
    basis: oneOf("badBasis", ["gross", "net"]),
  }),
  exclude_keywords: list(PROFILE_BOUNDS.exclude_keywords.maxItems, text(PROFILE_BOUNDS.exclude_keywords.maxLength)),
};

export type ProfileValidation = { ok: true; profile: Profile } | { ok: false; issues: readonly ProfileIssue[] };

function rootKeyIssues(document: Record<string, unknown>): ProfileIssue[] {
  const issues: ProfileIssue[] = [];
  if (!("schema" in document)) issues.push({ code: "wrongSchema", field: "schema" });
  for (const key of Object.keys(document)) {
    // `$defs` is a schema keyword, not data — accepted and dropped below.
    if (key === "$defs" || Object.hasOwn(SHAPE, key)) continue;
    issues.push(keyIssue(key, key));
  }
  return issues;
}

/**
 * Validates a parsed document against `profile.v1`. Client-side only for
 * the user's benefit: `PUT /v1/me/profile` validates again server-side,
 * and that check — not this one — is what the stored profile is trusted
 * against (T065).
 */
export function validateProfileDocument(input: unknown): ProfileValidation {
  if (!isRecord(input)) {
    return { ok: false, issues: [{ code: "notObject", field: "schema" }] };
  }
  const issues = rootKeyIssues(input);
  for (const [key, value] of Object.entries(input)) {
    // eslint-disable-next-line security/detect-object-injection -- guarded by the `Object.hasOwn` check immediately before this read.
    const validator = Object.hasOwn(SHAPE, key) ? SHAPE[key] : undefined;
    if (validator !== undefined) issues.push(...validator(value, key));
  }
  if (issues.length > 0) return { ok: false, issues };
  // `input`'s own `$defs` (if any) is spread first and then always
  // overwritten by the explicit key below, so it never needs stripping
  // out first — there is no point at which the two could coexist.
  return { ok: true, profile: { ...input, schema: PROFILE_SCHEMA, $defs: PLACEHOLDER_DEFS } };
}

/**
 * A pasted document that passed `profile.v1`, checked against the required set the way the server checks `set_profile`
 * (v0-36): overlaid on what the account already holds (`overlayPaste`), then every required field still missing is one
 * `missing` issue. Nothing is saved when any is reported. `stored` is `undefined` while the account's profile loads,
 * which reads as an empty one.
 */
export function requireCompleteProfile(result: ProfileValidation, stored: Profile | undefined): ProfileValidation {
  if (!result.ok) return result;
  const missing = missingPointers(overlayPaste(stored, result.profile));
  if (missing.length === 0) return result;
  return { ok: false, issues: missing.map((pointer) => ({ code: "missing", field: pointerField(pointer) })) };
}

/**
 * Parses and validates a pasted document. "This is not JSON" and "this
 * JSON is not a profile" are kept apart on purpose — they are different
 * problems with different fixes (T065 edge case). The required set is a separate step: `requireCompleteProfile`.
 */
export function parseProfilePaste(raw: string): ProfileValidation {
  if (raw.length > MAX_PASTE_CHARS) {
    return { ok: false, issues: [{ code: "tooLarge", field: "schema", max: MAX_PASTE_CHARS }] };
  }
  let parsed: unknown;
  try {
    parsed = JSON.parse(raw);
  } catch {
    // The parser's own message is developer-facing and untranslated, so
    // it never reaches the UI; there is no logging endpoint to send it to
    // either (and pasted text must not be shipped anywhere), so it is
    // dropped rather than reported.
    return { ok: false, issues: [{ code: "notJson", field: "schema" }] };
  }
  return validateProfileDocument(parsed);
}

export interface ProfileFormValues {
  readonly role_families: string[];
  readonly target_titles: string[];
  readonly seniority: string;
  readonly years_experience: string;
  readonly skills: string[];
  /** `code:level`, e.g. `es:native` — ARCHITECTURE §5/§7's own "en:C1" spelling. */
  readonly languages: string[];
}

export const EMPTY_PROFILE_FORM: ProfileFormValues = {
  role_families: [],
  target_titles: [],
  seniority: "",
  years_experience: "",
  skills: [],
  languages: [],
};

type ProfileLanguage = NonNullable<Profile["languages"]>[number];

function parseLanguageTag(tag: string, index: number): { entry?: ProfileLanguage; issue?: ProfileIssue } {
  const field = `languages[${String(index)}]`;
  const [code = "", level = ""] = tag.split(":", 2);
  if (!/^[a-z]{2}$/.test(code)) return { issue: { code: "badLanguageCode", field: `${field}.code` } };
  const match = CEFR_LEVELS.find((candidate) => candidate.toLowerCase() === level.toLowerCase());
  if (match === undefined) return { issue: { code: "badLevel", field: `${field}.level` } };
  return { entry: { code, level: match } };
}

/**
 * The inverse of `profileFromForm`: what the form shows when a user who
 * already has a profile returns to step 1 (T064's "back navigation ...
 * preserves what was entered" — for a saved profile, that means showing
 * what is actually stored, not a blank form). Only the fields the form
 * collects round-trip; a profile saved through the JSON paste with
 * fields the form does not expose (e.g. `location`, `min_salary`) keeps
 * those fields on the next save, because the mutation always starts
 * from `useProfile()`'s own document and only overwrites the fields
 * this form owns (see `ProfileForm`), never the whole object.
 */
export function profileToForm(profile: Profile): ProfileFormValues {
  return {
    role_families: profile.role_families ?? [],
    target_titles: profile.target_titles ?? [],
    seniority: profile.seniority ?? "",
    years_experience: profile.years_experience === undefined ? "" : String(profile.years_experience),
    skills: (profile.skills ?? []).map((skill) => skill.name ?? "").filter((name) => name.length > 0),
    languages: (profile.languages ?? []).map((language) => `${language.code}:${language.level}`),
  };
}

/** The document fields `ProfileForm` reads and writes; everything else on a stored profile is left untouched by it. */
const FORM_OWNED_KEYS = [
  "role_families",
  "target_titles",
  "seniority",
  "years_experience",
  "skills",
  "languages",
] as const;

/**
 * Overlays a validated `formProfile` onto whatever profile the account
 * already held, so saving through the plain form never wipes a field
 * the form has no control for (`location`, `min_salary`,
 * `employment_types`, `exclude_keywords`) — those only exist on a
 * profile built through the JSON paste (T065), and a user who paste
 * now edits through the form on a later visit must not lose them. Each
 * owned key is cleared first, then re-set only if the validated form
 * output still carries it, so clearing a tag field down to zero and
 * saving actually removes it rather than leaving the old value behind.
 */
export function mergeFormProfile(existing: Profile | undefined, formProfile: Profile): Profile {
  const merged: Record<string, unknown> = { ...existing };
  for (const key of FORM_OWNED_KEYS) {
    // eslint-disable-next-line @typescript-eslint/no-dynamic-delete, security/detect-object-injection -- `key` comes from the fixed FORM_OWNED_KEYS list above, never request input.
    delete merged[key];
    // eslint-disable-next-line security/detect-object-injection -- same fixed list, both the read and the write below.
    if (key in formProfile) merged[key] = formProfile[key];
  }
  merged["schema"] = PROFILE_SCHEMA;
  merged["$defs"] = formProfile.$defs;
  return merged as Profile;
}

/**
 * The form's values as a `profile.v1` document, then through the same
 * validator the paste uses — so the two routes cannot produce different
 * profiles (T065's "both routes produce the same stored profile").
 */
export function profileFromForm(values: ProfileFormValues): ProfileValidation {
  const issues: ProfileIssue[] = [];
  const languages: ProfileLanguage[] = [];
  values.languages.forEach((tag, index) => {
    const { entry, issue } = parseLanguageTag(tag, index);
    if (issue) issues.push(issue);
    if (entry) languages.push(entry);
  });
  const years = values.years_experience.trim();
  const document: Record<string, unknown> = { schema: PROFILE_SCHEMA };
  if (values.role_families.length > 0) document["role_families"] = values.role_families;
  if (values.target_titles.length > 0) document["target_titles"] = values.target_titles;
  if (values.seniority !== "") document["seniority"] = values.seniority;
  if (years !== "") document["years_experience"] = Number(years);
  if (values.skills.length > 0) document["skills"] = values.skills.map((name) => ({ name }));
  if (languages.length > 0) document["languages"] = languages;
  if (issues.length > 0) return { ok: false, issues };
  return validateProfileDocument(document);
}

/**
 * The fields a 422 `invalid_profile` names (JSON Pointers, error.v1's `fields`), as issues the form lists the way it
 * lists its own: "/languages/0/level" reads "languages[0].level"; "/" or "" is the document as a whole. `undefined`
 * for any other error, which keeps the generic message.
 */
export function serverIssues(body: unknown): ProfileIssue[] | undefined {
  const fields = isRecord(body) && isRecord(body["error"]) ? body["error"]["fields"] : undefined;
  if (!Array.isArray(fields) || fields.length === 0) return undefined;
  return fields
    .filter((pointer): pointer is string => typeof pointer === "string")
    .map((pointer) => {
      const parts = pointer.split("/").filter(Boolean);
      if (parts.length === 0) return { code: "serverRefusedRoot", field: "" };
      const field = parts.map((part) => (/^\d+$/.test(part) ? `[${part}]` : `.${part}`)).join("");
      return { code: "serverRefused", field: field.replace(/^\./, "") };
    });
}
