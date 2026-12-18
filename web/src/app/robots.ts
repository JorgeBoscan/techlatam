// T055: disallows every signed-in (or signed-in-adjacent) route and
// points at the sitemap.
//
// ARCHITECTURE §12.1 names the prefix as `/app/*`, but `(app)` is a
// Next.js *route group* — parentheses mean the segment is never part
// of the URL, so no page actually lives under a literal `/app/`
// path (confirmed against this lane's build output, `web/out/en/*`:
// the signed-in pages are `/en/jobs`, `/en/today`,
// `/en/onboarding[/list|/preferences]`, `/en/profile`, `/en/settings`,
// `/en/connect` — no `/en/app/...` anything). The rule below matches
// reality instead of the doc's example, per T055's own edge case
// ("reconcile, and make the robots rule match reality"). `/account-
// deleted` is added too: not inside `(app)`, but reachable only after
// a signed-in delete flow, and has no route-level `noindex` of its own
// to otherwise exclude it.
import type { MetadataRoute } from "next";

import { absoluteUrl } from "@/lib/seo/site";

// `output: "export"` (web/AGENTS.md: "static export only") needs this
// explicitly on every metadata route file — Next can't infer "no
// per-request logic here" on its own, and refuses to build without it.
export const dynamic = "force-static";

// "applications" (WP23/T084-T086, My applications): added the same way
// WP08/WP13's segments were — a new `(app)` route means a new entry
// here, or the disallow rule silently stops covering it (F19: an
// application record is job-specific user data, never a public search
// surface). `(app)/layout.tsx`'s own `noindex, nofollow` metadata
// already covers every page in this list too, including this one; this
// is the crawler-level backstop for user agents that don't fetch a page
// before deciding whether to crawl it.
const SIGNED_IN_PATH_SEGMENTS = [
  "jobs",
  "today",
  "applications",
  "onboarding",
  "profile",
  "settings",
  "privacy-center",
  "connect",
  "account-deleted",
  "account-suspended",
];

export default function robots(): MetadataRoute.Robots {
  return {
    rules: {
      userAgent: "*",
      allow: "/",
      disallow: SIGNED_IN_PATH_SEGMENTS.map((segment) => `/*/${segment}`),
    },
    sitemap: absoluteUrl("/sitemap.xml"),
  };
}
