import { siteOrigin } from "@/lib/seo/site";

/** The hosted sign-in service's address and this site's side of it. Everything comes from build-time settings. */
export interface AuthConfig {
  readonly domain: string;
  readonly clientId: string;
  /** Where the hosted UI sends the browser back to; registered on the app client (infra/modules/auth/client.tf). */
  readonly redirectUri: string;
  /** Where the hosted UI sends the browser after sign-out; registered too. */
  readonly logoutUri: string;
}

// A hostname, nothing else: a value with a scheme, path or port would turn every URL built below into something other
// than the Cognito domain.
const HOSTNAME = /^[a-z0-9.-]+$/i;
const CLIENT_ID = /^[a-z0-9]+$/i;

/** `undefined` when the build lacks either setting (or one is malformed): sign-in then says "not available". */
export function readAuthConfig(): AuthConfig | undefined {
  const domain = process.env.NEXT_PUBLIC_COGNITO_DOMAIN;
  const clientId = process.env.NEXT_PUBLIC_COGNITO_CLIENT_ID;
  if (
    domain === undefined ||
    clientId === undefined ||
    !HOSTNAME.test(domain) ||
    !domain.includes(".") ||
    !CLIENT_ID.test(clientId)
  ) {
    return undefined;
  }
  const origin = siteOrigin();
  return { domain, clientId, redirectUri: `${origin}/auth/callback`, logoutUri: `${origin}/` };
}

export function tokenEndpoint(config: AuthConfig): string {
  return `https://${config.domain}/oauth2/token`;
}

export function authorizeUrl(config: AuthConfig, params: { state: string; codeChallenge: string }): string {
  const url = new URL(`https://${config.domain}/oauth2/authorize`);
  url.searchParams.set("response_type", "code");
  url.searchParams.set("client_id", config.clientId);
  url.searchParams.set("redirect_uri", config.redirectUri);
  url.searchParams.set("scope", "openid email profile");
  url.searchParams.set("identity_provider", "Google");
  url.searchParams.set("state", params.state);
  url.searchParams.set("code_challenge", params.codeChallenge);
  url.searchParams.set("code_challenge_method", "S256");
  return url.toString();
}

/**
 * The hosted sign-out, then back to `path` on this site. Cognito only accepts a `logout_uri` that matches a registered
 * address exactly (infra/modules/auth/client.tf), so `path` is a plain local path: no query, no fragment, never a
 * full address. Anything else throws instead of building an address the hosted UI would refuse or, worse, follow.
 */
export function logoutUrl(config: AuthConfig, path = "/"): string {
  if (!/^\/(?!\/)[^?#]*$/.test(path)) throw new Error("logout path must be a local path without a query or fragment");
  const url = new URL(`https://${config.domain}/logout`);
  url.searchParams.set("client_id", config.clientId);
  url.searchParams.set("logout_uri", config.logoutUri.replace(/\/$/, "") + path);
  return url.toString();
}
