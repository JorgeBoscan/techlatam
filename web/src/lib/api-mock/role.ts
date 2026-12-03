/**
 * The stand-in's active-role flag, deliberately kept in its own module
 * with no fixture imports.
 *
 * `DevRoleSwitch` (a development-only affordance) needs to read and set
 * it synchronously. While it lived inside `store.ts`'s `world`, that
 * single static import pulled `fixtures/users.ts` and `fixtures/jobs.ts`
 * — every fixture job, including the deliberate `<script>` title — into
 * the production bundle, even though the component returns `null` there
 * (C-011; enforced by `scripts/check-no-job-text.ts`). A mutable flag is
 * not fixture data, so it does not belong in the fixture graph.
 */
export type MockRole = "user" | "admin";

/** `localStorage.tl.e2eRole`, read once below. See `seedRoleFromE2eStorage()`. */
const E2E_ROLE_STORAGE_KEY = "tl.e2eRole";

/**
 * Review cycle 5's finding: `DevRoleSwitch` (the UI control) returns `null`
 * in every production build, by design (T059), and the Playwright e2e
 * build is a production build — so no click can ever reach `setMockRole`.
 * This reads a storage seed instead, written by `page.addInitScript`
 * before the test's first navigation (`onboarding.spec.ts`'s
 * `switchToBlankAccount`), the same idea `i18n/theme.ts`'s
 * `readStoredTheme()` uses for its own storage read.
 *
 * Review cycle 6's finding: this branch is gated on
 * `NEXT_PUBLIC_E2E_MOCK_BUILD`, but `npm run build` never SETS that var,
 * it only leaves it unset — and Next only inlines/folds a `NEXT_PUBLIC_*`
 * check when the var is actually set at build time (`src/types/env.d.ts`).
 * So in `npm run build` this is NOT dead code the minifier removes: the
 * branch ships verbatim as a runtime comparison against Next's `process`
 * shim, whose `env` is `{}` in the browser, so the comparison always
 * reads `undefined !== "1"` and falls through to `"user"`. The safety
 * here is behavioural, not static-elimination: the shim can never hold
 * `"1"` outside a build that sets it, and the strict CSP (no third-party
 * scripts) means nothing else can set `window.localStorage.tl.e2eRole`
 * and flip it either. `role.ts` stays the right file regardless — it
 * imports nothing from the fixture graph, so even verbatim inclusion
 * ships no fixture content (unlike `DevRoleSwitch`, which T059 keeps out
 * of the bundle a different way).
 */
function seedRoleFromE2eStorage(): MockRole | undefined {
  if (process.env.NEXT_PUBLIC_E2E_MOCK_BUILD !== "1") return undefined;
  try {
    return window.localStorage.getItem(E2E_ROLE_STORAGE_KEY) === "admin" ? "admin" : undefined;
  } catch {
    // localStorage throws in private/blocked-storage modes; falling back to "user" is the safe direction
    return undefined;
  }
}

let activeRole: MockRole = seedRoleFromE2eStorage() ?? "user";

/** The development affordance for switching the seeded session (T027). */
export function setMockRole(role: MockRole): void {
  activeRole = role;
}

export function getMockRole(): MockRole {
  return activeRole;
}

/** Part of `resetMockState()`: back to the seeded default. */
export function resetMockRole(): void {
  activeRole = "user";
}
