import { ApiError } from "@/lib/api-mock/errors";
import { USER_PREFERENCES, USER_PROFILE } from "@/lib/api-mock/fixtures/users";
import type { UserState } from "@/lib/api-mock/store";
import { canonicalWorkMode } from "@/lib/api-mock/work-mode";
import requiredProfile from "@/lib/required-profile.json";
import type { components } from "@/types/api";

type Profile = components["schemas"]["profile.v1"];
type CountryCode = NonNullable<NonNullable<Profile["location"]>["country"]>;

/**
 * The required profile set: the `x-required-profile` keyword of `schemas/mcp/set_profile.input.json`, the one place
 * the list is written (the server reads the same file). `src/lib/required-profile.json` is a generated copy of just
 * that list (scripts/write-required-profile.ts, run by `npm run write:generated`): the bundler cannot import the
 * schema from outside web/. A drift test in index.test.ts fails when the copy and the schema differ.
 */
export const REQUIRED_POINTERS: readonly string[] = requiredProfile.required;

function present(doc: unknown, pointer: string): boolean {
  let node: unknown = doc;
  for (const key of pointer.slice(1).split("/")) {
    if (typeof node !== "object" || node === null || !Object.hasOwn(node, key)) return false;
    node = Reflect.get(node, key) as unknown;
  }
  if (typeof node === "string") return node !== "";
  if (Array.isArray(node)) return node.length > 0;
  return node !== null && node !== undefined;
}

/** The required pointers `doc` does not hold, in declared order. Names fields only, never values. */
export function missingPointers(doc: Profile): string[] {
  return REQUIRED_POINTERS.filter((pointer) => !present(doc, pointer));
}

/** `profile_complete` as the server computes it: a profile exists and nothing required is missing. */
export function isProfileComplete(state: UserState): boolean {
  return state.hasProfile && missingPointers(state.profile).length === 0;
}

/**
 * The preference fields of profile.v1: a `source=paste` save keeps the stored value of every one the body leaves
 * out, like `set_profile` does (the CV part is replaced).
 */
export const PREFERENCE_KEYS = [
  "location",
  "work_modes",
  "employment_types",
  "min_salary",
  "exclude_keywords",
  "include_no_salary",
] as const;

type Source = "form" | "paste" | undefined;

/** Every entry canonical, empty entries and repeats dropped, order kept. */
export function canonicalWorkModes(modes: readonly string[]): string[] {
  return [...new Set(modes.map(canonicalWorkMode).filter((mode) => mode !== ""))];
}

function incompleteError(fields: string[]): ApiError {
  const message = "The profile is missing required fields. The fields list names them.";
  return new ApiError(422, "invalid_profile", message, { error: { code: "invalid_profile", message, fields } });
}

/**
 * The server's rule for a write that would leave the profile incomplete (FR-020): refused when the stored profile is
 * complete, from any path and source, or when the path checks the result (`always`: paste). A write over an incomplete
 * stored profile is accepted, so the form's step 1 and step 2 can save their halves.
 */
function refuseIfIncomplete(state: UserState, result: Pick<UserState, "profile">, always: boolean): void {
  if (!always && !isProfileComplete(state)) return;
  const fields = missingPointers(result.profile);
  if (fields.length > 0) throw incompleteError(fields);
}

/**
 * `PUT /v1/me/profile`. The CV part is replaced and the preference fields the body leaves out keep their stored values
 * (every source, like the server). Work modes are stored canonical. `source=paste` must hold the required set; any
 * source is refused when it would turn a complete profile into an incomplete one. The form save over an incomplete
 * profile is not checked (short-form step 1 saves its half alone). A refusal stores nothing.
 */
export function saveProfile(state: UserState, body: Profile, source: Source): Profile {
  const kept = Object.fromEntries(
    // eslint-disable-next-line security/detect-object-injection -- PREFERENCE_KEYS is this module's own fixed list
    PREFERENCE_KEYS.filter((key) => !(key in body)).map((key) => [key, state.profile[key]]),
  );
  const result: Profile = { ...kept, ...body };
  if (result.work_modes) result.work_modes = canonicalWorkModes(result.work_modes);
  refuseIfIncomplete(state, { profile: result }, source === "paste");
  state.profile = result;
  state.hasProfile = true;
  // No source parameter (the Profile page's own save): the stored source stays; a first save reads as form.
  state.profileSource = source ?? state.profileSource ?? "form";
  return state.profile;
}

type Preferences = components["schemas"]["Preferences"];

/**
 * `PUT /v1/me/preferences`: the body merges over the stored preferences; work modes are stored canonical; a write that
 * would turn a complete profile into an incomplete one is refused (FR-020). The stand-in keeps the preferences wire
 * shape apart from the profile document, so the country and work modes also go to the profile, as the server keeps one.
 */
export function savePreferences(state: UserState, body: Preferences): Preferences {
  const preferences: Preferences = { ...state.preferences, ...body };
  if (preferences.work_modes) preferences.work_modes = canonicalWorkModes(preferences.work_modes);
  const profile: Profile = { ...state.profile };
  if (body.work_modes) profile.work_modes = preferences.work_modes ?? [];
  if (body.country) profile.location = { ...profile.location, country: body.country as CountryCode };
  refuseIfIncomplete(state, { profile }, false);
  state.profile = profile;
  state.preferences = preferences;
  state.hasPreferences = true;
  return state.preferences;
}

/** What `simulateMockSetProfile` does to one account: a complete profile and preferences, source `mcp`. */
export function simulateSetProfile(state: UserState): void {
  state.mcpSimulated = true;
  state.profile = structuredClone(USER_PROFILE);
  state.preferences = structuredClone(USER_PREFERENCES);
  state.hasProfile = true;
  state.hasPreferences = true;
  state.profileSource = "mcp";
}
