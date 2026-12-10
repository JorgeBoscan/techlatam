import type { components } from "@/types/api";

type Profile = components["schemas"]["profile.v1"];
type Preferences = components["schemas"]["Preferences"];

/**
 * The required profile set (v0-36, FR-018): what a profile must hold before the list opens. The one written list is
 * `x-required-profile` in `schemas/mcp/set_profile.input.json`, which the server reads; these two are the website's
 * split of it by onboarding step, and `required-profile.test.ts` fails when either changes without the other.
 *
 * Step 1's short form holds the CV half; step 2 holds the preferences half. The paste box and the Profile page check
 * the union, after overlaying the paste on the stored profile (`overlayPaste`).
 */
export const FORM_STEP1_REQUIRED = ["/target_titles", "/skills", "/languages"] as const;
export const FORM_STEP2_REQUIRED = ["/location/country", "/work_modes"] as const;
export const REQUIRED_PROFILE: readonly string[] = [...FORM_STEP2_REQUIRED, ...FORM_STEP1_REQUIRED];

/** `"/location/country"` as the dotted name the issue list shows: `location.country`. */
export function pointerField(pointer: string): string {
  return pointer.slice(1).replaceAll("/", ".");
}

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

/** The pointers of `required` that `doc` does not hold, in order. Names fields only, never values. */
export function missingPointers(doc: unknown, required: readonly string[] = REQUIRED_PROFILE): string[] {
  return required.filter((pointer) => !present(doc, pointer));
}

/**
 * What the account holds as one document: the profile, with the country and work modes of the separate
 * `Preferences` filling what the profile leaves blank (the same fold the Profile form reads with).
 */
export function storedProfile(profile: Profile | undefined, preferences: Preferences | undefined): Profile | undefined {
  if (profile === undefined) return undefined;
  const merged: Profile = { ...profile };
  type Country = NonNullable<Profile["location"]>["country"];
  const country = (profile.location?.country ?? preferences?.country) as Country;
  if (country) merged.location = { ...profile.location, country };
  merged.work_modes = profile.work_modes?.length ? profile.work_modes : (preferences?.work_modes ?? []);
  return merged;
}

/** The preference half of `profile.v1`: a paste that leaves one out keeps the stored value, like `set_profile`. */
const PREFERENCE_KEYS = ["location", "work_modes", "employment_types", "min_salary", "exclude_keywords"] as const;

/**
 * The server's rule for a pasted document: the CV half is replaced by the paste, the preference half comes from the
 * paste where it has it and from the stored profile where it does not.
 */
export function overlayPaste(stored: Profile | undefined, pasted: Profile): Profile {
  const kept = Object.fromEntries(
    // eslint-disable-next-line security/detect-object-injection -- PREFERENCE_KEYS is this module's own fixed list
    PREFERENCE_KEYS.filter((key) => !(key in pasted) && stored?.[key] !== undefined).map((key) => [key, stored?.[key]]),
  );
  return { ...kept, ...pasted };
}
