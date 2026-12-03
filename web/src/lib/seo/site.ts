// T053: the one place the site's absolute origin is configured. Never
// a hardcoded domain anywhere else (web/AGENTS.md's spirit for secrets
// and config applies the same way to an environment-specific value):
// `dev` and `prod` need different origins, and a canonical URL built
// against the wrong one is worse than no canonical at all.
//
// `NEXT_PUBLIC_SITE_URL` follows the same naming pattern as the other
// build-time-configured URLs in this app (`NEXT_PUBLIC_MCP_URL` in
// `components/app/tokens/mcp-config.ts`, `NEXT_PUBLIC_API_BASE_URL` in
// `lib/api-client.ts`) even though every caller here runs only at
// build time (`generateMetadata`, `sitemap.ts`, `robots.ts`) and never
// ships to the browser — consistency with the established pattern over
// a one-off unprefixed name. The domain itself is already registered
// and recorded, not a default invented here: `docs/DECISIONS.md:13`,
// `docs/ARCHITECTURE.md:510`, `docs/PRD.md:386`.
const DEFAULT_SITE_ORIGIN = "https://techlatam.dev";

/** The site's absolute origin, no trailing slash. */
export function siteOrigin(): string {
  const raw = process.env.NEXT_PUBLIC_SITE_URL;
  const origin = raw !== undefined && raw !== "" ? raw : DEFAULT_SITE_ORIGIN;
  return origin.endsWith("/") ? origin.slice(0, -1) : origin;
}

/** `path` must start with "/". Returns an absolute URL against the configured origin. */
export function absoluteUrl(path: string): string {
  return `${siteOrigin()}${path}`;
}
