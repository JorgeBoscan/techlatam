import { clearStoredAddedJobs } from "@/lib/api-mock/added-jobs";
import {
  EMPTY_PREFERENCES,
  EMPTY_PROFILE,
  SESSIONS,
  STEP_ONE_PROFILE,
  USER_INITIAL_DISCARD_REASONS,
  USER_INITIAL_STATUSES,
  USER_PREFERENCES,
  USER_PROFILE,
  USER_TOKENS,
} from "@/lib/api-mock/fixtures/users";
import { resetMockReports } from "@/lib/api-mock/reports";
import { getMockRole, type MockRole, resetMockRole } from "@/lib/api-mock/role";
import { resetMockSecondFactor } from "@/lib/api-mock/second-factor";
import type { components } from "@/types/api";

type Session = components["schemas"]["Session"];
type Profile = components["schemas"]["profile.v1"];
type Preferences = components["schemas"]["Preferences"];
type PersonalToken = components["schemas"]["PersonalToken"];
type ApplicationStatus = components["schemas"]["ApplicationStatus"];

export interface UserState {
  session: Omit<Session, "onboarding">;
  profile: Profile;
  hasProfile: boolean;
  /** `onboarding.profile_source`: how the profile was last written; null with no profile. */
  profileSource: "form" | "paste" | "mcp" | null;
  /** True once the e2e hook below has made this account look as if an assistant called `set_profile`. */
  mcpSimulated: boolean;
  preferences: Preferences;
  hasPreferences: boolean;
  tokens: PersonalToken[];
  /** Plaintext values, kept only so the mock can mint them once — never read back by any route handler. */
  tokenSecrets: Map<string, string>;
  statuses: Map<string, ApplicationStatus>;
  /** `Job.discard_reason`: the owner's reason, kept only while the status is `discarded`. */
  discardReasons: Map<string, string>;
  deleted: boolean;
}

/**
 * `sessionStorage.tl.mockStatuses`, the status map's only link across a
 * full page navigation. Every in-app navigation in this repo is a plain
 * `<a href>` (`job-card.tsx`'s own comment: deliberate, for scroll
 * restoration — there is no `next/link` anywhere in `src/`), so the
 * `world` module variable this file otherwise relies on is re-created
 * from scratch on every Today/My applications/job-detail page load.
 * Without this, FR-039's cross-screen propagation (WP23/T086) could
 * never be proven honestly against the stand-in: a status set on one
 * page would always appear to "propagate" to the next only because that
 * next page re-seeds the same fixture default, not because the change
 * carried over. `role.ts`'s `tl.e2eRole` is the same idea for the active
 * role; this is its counterpart for statuses, and — unlike that one —
 * not gated to the e2e build, since a developer reloading `npm run dev`
 * while the mock is enabled has the same reasonable expectation that a
 * status they just set survives the next page they click to.
 */
/** Keyed per role (never just `getMockRole()`'s snapshot at module load) so a dev-only role switch never bleeds one role's statuses into the other's seed. */
function statusStorageKey(): string {
  return `tl.mockStatuses.${getMockRole()}`;
}

function readStoredStatuses(): [string, ApplicationStatus][] | undefined {
  if (typeof window === "undefined") return undefined;
  try {
    const raw = window.sessionStorage.getItem(statusStorageKey());
    return raw ? (JSON.parse(raw) as [string, ApplicationStatus][]) : undefined;
  } catch {
    // sessionStorage unavailable (private/blocked-storage mode): fall back to the seeded fixture.
    return undefined;
  }
}

/** Called after every write to `statuses` (`index.ts`'s `handleUpdateJobStatus`) — see `readStoredStatuses` for why. */
export function persistStatuses(statuses: ReadonlyMap<string, ApplicationStatus>): void {
  if (typeof window === "undefined") return;
  try {
    window.sessionStorage.setItem(statusStorageKey(), JSON.stringify([...statuses]));
  } catch {
    // Storage unavailable: the change still applies in memory for this page load.
  }
}

function clearStoredStatuses(): void {
  if (typeof window === "undefined") return;
  try {
    window.sessionStorage.removeItem("tl.mockStatuses.user");
    window.sessionStorage.removeItem("tl.mockStatuses.admin");
  } catch {
    // Nothing to clear if storage threw in the first place.
  }
}

// Same reasoning as the status pair above, for the token *list*
// (id/name/created_at/last_used_at) — WP23's v0 journey (T098) found
// `connect-tokens.spec.ts`'s own "reload, see the name" step already
// failing the first time this lane's e2e suite ever actually ran (FIX 1
// unblocked that run; nothing had run it end to end before). Deliberately
// excludes `tokenSecrets`: the plaintext value must NOT survive a reload
// — "unrecoverable after a reload" is the feature connect-tokens.spec.ts
// itself asserts, and persisting the secret here would quietly break it.
function tokenStorageKey(): string {
  return `tl.mockTokens.${getMockRole()}`;
}

function readStoredTokens(): PersonalToken[] | undefined {
  if (typeof window === "undefined") return undefined;
  try {
    const raw = window.sessionStorage.getItem(tokenStorageKey());
    return raw ? (JSON.parse(raw) as PersonalToken[]) : undefined;
  } catch {
    return undefined;
  }
}

/** Called after every write to `tokens` (`index.ts`'s create/revoke handlers) — see `readStoredTokens` for why. */
export function persistTokens(tokens: readonly PersonalToken[]): void {
  if (typeof window === "undefined") return;
  try {
    window.sessionStorage.setItem(tokenStorageKey(), JSON.stringify(tokens));
  } catch {
    // Storage unavailable: the change still applies in memory for this page load.
  }
}

function clearStoredTokens(): void {
  if (typeof window === "undefined") return;
  try {
    window.sessionStorage.removeItem("tl.mockTokens.user");
    window.sessionStorage.removeItem("tl.mockTokens.admin");
  } catch {
    // Nothing to clear if storage threw in the first place.
  }
}

function freshUserState(): UserState {
  return {
    session: { ...SESSIONS.user },
    profile: structuredClone(USER_PROFILE),
    hasProfile: true,
    profileSource: "form",
    mcpSimulated: false,
    preferences: structuredClone(USER_PREFERENCES),
    hasPreferences: true,
    tokens: readStoredTokens() ?? structuredClone(USER_TOKENS),
    tokenSecrets: new Map(),
    statuses: new Map(readStoredStatuses() ?? USER_INITIAL_STATUSES),
    discardReasons: new Map(USER_INITIAL_DISCARD_REASONS),
    deleted: false,
  };
}

/**
 * The blank account ("admin" seed) with onboarding step 1 saved and nothing else: titles, skills and languages, no
 * location, no work modes and empty preferences (an incomplete profile, `profile_complete` false). An e2e sets this
 * sessionStorage key (addInitScript) to start there, because the profile itself lives only in this page's memory and a
 * sign-in reloads the page.
 */
export const MOCK_PROFILE_SAVED_KEY = "tl.mockProfileSaved.admin";

/**
 * The blank account ("admin" seed) with a complete profile and preferences saved through the website form
 * (`profile_complete` true, source `form`): the account of a person who finished onboarding. Same sessionStorage
 * mechanism as `MOCK_PROFILE_SAVED_KEY`; when both keys are set, this one wins.
 */
export const MOCK_PROFILE_COMPLETE_KEY = "tl.mockProfileComplete.admin";

function seeded(key: string): boolean {
  if (typeof window === "undefined") return false;
  try {
    return window.sessionStorage.getItem(key) !== null;
  } catch {
    return false;
  }
}

function freshAdminState(): UserState {
  const complete = seeded(MOCK_PROFILE_COMPLETE_KEY);
  const profileSaved = complete || seeded(MOCK_PROFILE_SAVED_KEY);
  const seedProfile = profileSaved ? STEP_ONE_PROFILE : EMPTY_PROFILE;
  return {
    session: { ...SESSIONS.admin },
    profile: structuredClone(complete ? USER_PROFILE : seedProfile),
    hasProfile: profileSaved,
    profileSource: profileSaved ? "form" : null,
    mcpSimulated: false,
    preferences: structuredClone(complete ? USER_PREFERENCES : EMPTY_PREFERENCES),
    hasPreferences: complete,
    tokens: readStoredTokens() ?? [],
    tokenSecrets: new Map(),
    // WP23's v0 journey (T098) found this hardcoded to `new Map()`: a
    // status set while on the "admin" seed (the blank-account trick
    // every onboarding e2e test uses) never survived the next page's
    // full reload, unlike `freshUserState()` three lines up, which
    // already reads it back correctly — the one-line omission this
    // mirrors that fix exactly.
    statuses: new Map(readStoredStatuses() ?? []),
    discardReasons: new Map(),
    deleted: false,
  };
}

/** A small artificial delay on every response (T027) — zero in tests. */
export const DEFAULT_LATENCY_MS = 10;

export interface RouteFailure {
  status: number;
  code?: string;
  message?: string;
}

interface MockWorld {
  latencyMs: number;
  states: Record<MockRole, UserState>;
  routeFailures: Map<string, RouteFailure>;
}

function freshWorld(): MockWorld {
  return {
    latencyMs: DEFAULT_LATENCY_MS,
    states: { user: freshUserState(), admin: freshAdminState() },
    routeFailures: new Map(),
  };
}

let world = freshWorld();

/** Clears all mutation and configuration state. Call from test setup so suites don't leak into each other (T027). */
export function resetMockState(): void {
  clearStoredStatuses();
  clearStoredTokens();
  clearStoredAddedJobs();
  resetMockReports();
  world = freshWorld();
  resetMockRole();
  resetMockSecondFactor();
}

// `setMockRole`/`getMockRole` live in `role.ts` (see that file) and are
// re-exported here so every existing `api-mock`/`api-mock/store` import
// keeps working.
export { getMockRole, type MockRole, setMockRole } from "@/lib/api-mock/role";

export function currentUserState(): UserState {
  return world.states[getMockRole()];
}

/** Configurable latency (T027): tests want it at zero, `npm run dev` wants it visible. */
export function setMockLatencyMs(ms: number): void {
  world.latencyMs = ms;
}

export function getMockLatencyMs(): number {
  return world.latencyMs;
}

/**
 * Makes a given route fail on its next calls, so error branches that a
 * real server would occasionally produce (a `501`, a `503`, a timeout) are
 * reachable in tests and in `npm run dev` (T027).
 *
 * `routeKey` is `"<METHOD> <path>"` using the same literal path template
 * the contract declares, e.g. `"GET /v1/jobs/{id}"`.
 */
export function setMockRouteFailure(routeKey: string, failure: RouteFailure): void {
  world.routeFailures.set(routeKey, failure);
}

export function clearMockRouteFailure(routeKey: string): void {
  world.routeFailures.delete(routeKey);
}

export function clearAllMockRouteFailures(): void {
  world.routeFailures.clear();
}

export function getMockRouteFailure(routeKey: string): RouteFailure | undefined {
  return world.routeFailures.get(routeKey);
}

/** Test-only (the app reads `status` on the jobs it gets): the active user's application statuses in the stand-in API. */
export function getMockJobStatuses(): Record<string, ApplicationStatus> {
  return Object.fromEntries(currentUserState().statuses);
}

export function delay(ms: number): Promise<void> {
  if (ms <= 0) return Promise.resolve();
  return new Promise((resolve) => setTimeout(resolve, ms));
}
