import { afterEach, describe, expect, it, vi } from "vitest";

import { authorizeUrl, logoutUrl, readAuthConfig } from "./config";

afterEach(() => {
  vi.unstubAllEnvs();
});

function stubConfig(domain: string | undefined, clientId: string | undefined): void {
  vi.stubEnv("NEXT_PUBLIC_COGNITO_DOMAIN", domain);
  vi.stubEnv("NEXT_PUBLIC_COGNITO_CLIENT_ID", clientId);
  vi.stubEnv("NEXT_PUBLIC_SITE_URL", "https://e2e.test/");
}

describe("readAuthConfig", () => {
  it("builds the redirect and logout addresses from the site address", () => {
    stubConfig("auth.example.test", "exampleclientid");
    expect(readAuthConfig()).toStrictEqual({
      domain: "auth.example.test",
      clientId: "exampleclientid",
      redirectUri: "https://e2e.test/auth/callback",
      logoutUri: "https://e2e.test/",
    });
  });

  it.each([
    [undefined, "exampleclientid"],
    ["auth.example.test", undefined],
    ["", "exampleclientid"],
    ["auth.example.test", ""],
    ["https://auth.example.test", "exampleclientid"],
    ["auth.example.test/evil", "exampleclientid"],
    ["auth.example.test:8443", "exampleclientid"],
    ["auth.example.test", "id with space"],
  ])("is undefined for domain %j and client id %j", (domain, clientId) => {
    stubConfig(domain, clientId);
    expect(readAuthConfig()).toBeUndefined();
  });
});

describe("URLs", () => {
  const config = {
    domain: "auth.example.test",
    clientId: "exampleclientid",
    redirectUri: "https://e2e.test/auth/callback",
    logoutUri: "https://e2e.test/",
  };

  it("authorizeUrl carries the code flow, Google, the state and an S256 challenge", () => {
    const url = new URL(authorizeUrl(config, { state: "st", codeChallenge: "ch" }));
    expect(`${url.origin}${url.pathname}`).toBe("https://auth.example.test/oauth2/authorize");
    expect(url.search).toContain("scope=openid+email+profile");
    expect(Object.fromEntries(url.searchParams)).toStrictEqual({
      response_type: "code",
      client_id: "exampleclientid",
      redirect_uri: "https://e2e.test/auth/callback",
      scope: "openid email profile",
      identity_provider: "Google",
      state: "st",
      code_challenge: "ch",
      code_challenge_method: "S256",
    });
  });

  it("logoutUrl names the client and the logout address", () => {
    const url = new URL(logoutUrl(config));
    expect(`${url.origin}${url.pathname}`).toBe("https://auth.example.test/logout");
    expect(Object.fromEntries(url.searchParams)).toStrictEqual({
      client_id: "exampleclientid",
      logout_uri: "https://e2e.test/",
    });
  });

  it("logoutUrl returns to the page asked for: the exact logout_uri Cognito has registered", () => {
    const url = new URL(logoutUrl(config, "/es/account-deleted"));
    expect(url.searchParams.get("logout_uri")).toBe("https://e2e.test/es/account-deleted");
  });

  it.each([
    "//evil.example",
    "https://evil.example/",
    "es/account-deleted",
    "/es/sign-in?return=%2Fen%2Ftoday",
    "/es/x#y",
    "",
  ])(
    "logoutUrl refuses %j as a page: only a local path with no query or fragment can match a registered address",
    (path) => {
      expect(() => logoutUrl(config, path)).toThrow();
    },
  );
});
