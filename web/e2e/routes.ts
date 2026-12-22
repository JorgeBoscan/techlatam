// The one list of every route the site serves. WP07's shell spec (T036),
// WP08's no-JavaScript sweep (T042) and WP23's responsive sweep (T099) all
// enumerate from this module instead of keeping a private copy each, which
// is how a route silently goes untested (WP02 T104).
//
// Literal, not derived: plan.md's route tree exists now
// (`web/src/app/[locale]/(public|app)/...`), but generating this list from
// the App Router's file tree would need a build step this file does not
// have, and — more importantly — would stop "adding a route is a review
// checkpoint" from being enforceable: a PR that adds a page without adding
// it here should be rejected on sight, which only works if this list is
// hand-maintained. **WP23's own handover note records that this file was
// stale (just "/") through eight approved lanes before this sweep — the
// predicted failure mode this comment already named, which is exactly why
// the sweep exists.**
//
// Self-contained (no "@/..." alias import): this file is consumed by
// Playwright specs (path-alias resolution works there) but the intent,
// matching every other e2e file in this directory, is to need nothing
// from `src/` to stay correct across a lane boundary.

export type Locale = "en" | "es" | "pt";

export interface Route {
  /** Path relative to the locale segment, e.g. "/" or "/countries". Representative (English) when `pathByLocale` overrides it. */
  path: string;
  /** "public": no session required. "app": requires sign-in. */
  access: "public" | "app";
  /**
   * Only set when the path itself differs by locale — just the country
   * detail route today (ARCHITECTURE §12.2: each locale gets its own
   * literal segment, `/tech-jobs`, `/empleos-tecnologia`, `/vagas-tecnologia`,
   * and even "mexico" the slug is shared, so only the segment varies here).
   */
  pathByLocale?: Record<Locale, string>;
  /**
   * The default seeded e2e session ("user", `api-mock/fixtures/users.ts`)
   * starts fully onboarded, which redirects every onboarding page straight
   * to Today (onboarding.spec.ts's header comment). Onboarding's own pages
   * need the blank-account ("admin") seed to render at all without
   * redirecting away before any responsive/accessibility check can run.
   */
  seedRole?: "admin";
}

export const ROUTES: Route[] = [
  // Public
  { path: "/", access: "public" },
  { path: "/how-it-works", access: "public" },
  { path: "/faq", access: "public" },
  { path: "/countries", access: "public" },
  { path: "/sources", access: "public" },
  { path: "/coverage", access: "public" },
  { path: "/quality", access: "public" },
  { path: "/privacy", access: "public" },
  { path: "/terms", access: "public" },
  { path: "/maintenance", access: "public" },
  { path: "/sign-in", access: "public" },
  // Pure static markup, no session read (page.tsx's own comment) — safe
  // to visit directly without having actually deleted an account first.
  { path: "/account-deleted", access: "public" },
  // Static notice for a banned account after the hosted sign-out (v0-38); no session read either.
  { path: "/account-suspended", access: "public" },
  {
    path: "/tech-jobs/mexico",
    access: "public",
    pathByLocale: {
      en: "/tech-jobs/mexico",
      es: "/empleos-tecnologia/mexico",
      pt: "/vagas-tecnologia/mexico",
    },
  },
  {
    path: "/tech-jobs/mexico/design",
    access: "public",
    pathByLocale: {
      en: "/tech-jobs/mexico/design",
      es: "/empleos-tecnologia/mexico/diseno",
      pt: "/vagas-tecnologia/mexico/design",
    },
  },
  // Signed in
  { path: "/today", access: "app" },
  { path: "/applications", access: "app" },
  { path: "/connect", access: "app" },
  // The consent page; with no request id it shows its "link no longer valid" state.
  { path: "/oauth", access: "app" },
  { path: "/profile", access: "app" },
  // The monthly AI run (v0-42, F12): the stand-in's default scenario shows consent given and the upload card.
  { path: "/ai-run", access: "app" },
  // CV tailoring (v1-37, F22): the stand-in's default scenario has no consent yet, so the sweeps see the consent card.
  { path: "/tailor?id=00000000-0000-4000-8000-000000000005", access: "app" },
  { path: "/settings", access: "app" },
  // The Privacy center (v1-33, F21): consents, download, consent history, delete.
  { path: "/privacy-center", access: "app" },
  // The add-a-job dialog (F18); `?from=` only says where it returns to.
  { path: "/add-job?from=today", access: "app" },
  // Admin overview: needs the admin session ("admin" seed); a user session gets the not-found page.
  { path: "/admin", access: "app", seedRole: "admin" },
  // Users and waitlist (v0-25): same admin session.
  { path: "/admin/users", access: "app", seedRole: "admin" },
  // Sources and Re-run (v1-21): same admin session; added so the responsive and a11y sweeps cover the tab.
  { path: "/admin/sources", access: "app", seedRole: "admin" },
  { path: "/admin/reports", access: "app", seedRole: "admin" },
  // jobId(5) (api-mock/fixtures/jobs.ts), the same deterministic
  // short-title fixture job-detail.spec.ts uses as its "ordinary" case.
  { path: "/jobs?id=00000000-0000-4000-8000-000000000005", access: "app" },
  { path: "/onboarding", access: "app", seedRole: "admin" },
  { path: "/onboarding/preferences", access: "app", seedRole: "admin" },
  { path: "/onboarding/list", access: "app", seedRole: "admin" },
];
