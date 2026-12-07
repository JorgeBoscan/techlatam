// Declaring the `NEXT_PUBLIC_*` vars the website reads is not only about
// types: Next inlines `process.env.NEXT_PUBLIC_X` at build time *only*
// for dot-notation member access. Without these declarations, strict
// `noPropertyAccessFromIndexSignature` forces `process.env["..."]`, which
// webpack's DefinePlugin does not match — the value then compiles to a
// runtime lookup on Next's `process` shim, and any branch guarded by it
// survives into the bundle instead of being eliminated. That is exactly
// what shipped `api-mock/**` (fixtures and all) to every visitor.
declare namespace NodeJS {
  interface ProcessEnv {
    /** `"1"`/`"true"` selects the in-memory stand-in API. Must be unset for a production build (C-011). */
    NEXT_PUBLIC_API_MOCK?: string;
    /**
     * `"1"` marks the Playwright e2e build (`npm run build:e2e`), the one
     * build allowed to enable the stand-in. See `lib/api-client.ts`'s
     * C-011 check.
     */
    NEXT_PUBLIC_E2E_MOCK_BUILD?: string;
    /** Base URL of the real techlatam API. Required when `NEXT_PUBLIC_API_MOCK` is unset. */
    NEXT_PUBLIC_API_BASE_URL?: string;
    /** The site's own absolute origin (T053), used to build canonical URLs and hreflang alternates at build time. Defaults to the production domain when unset — see `lib/seo/site.ts`. */
    NEXT_PUBLIC_SITE_URL?: string;
    /** The MCP server's address, ending in `/mcp`: shown in the connect snippets and on the landing page. Defaults to production when unset or empty — see `components/app/tokens/mcp-config.ts`. */
    NEXT_PUBLIC_MCP_URL?: string;
    /** Hostname only (no scheme, no path) of Cognito's hosted sign-in domain. Unset: real-mode sign-in shows "not available". See `lib/auth/config.ts`. */
    NEXT_PUBLIC_COGNITO_DOMAIN?: string;
    /** The Cognito app client id (a public client, no secret). Unset: real-mode sign-in shows "not available". */
    NEXT_PUBLIC_COGNITO_CLIENT_ID?: string;
    /** `"1"` marks a build that will be deployed: `scripts/check-addresses.ts` then requires all three addresses (https, MCP ending in `/mcp`). Read only by that script. */
    DEPLOY_BUILD?: string;
  }
}
