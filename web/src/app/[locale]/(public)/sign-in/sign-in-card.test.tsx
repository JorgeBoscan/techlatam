process.env.NEXT_PUBLIC_API_MOCK = "1";

import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { t } from "@/i18n/dictionaries";
import { SUPPORTED_LOCALES } from "@/i18n/locales";
import { resetMockState, setMockLatencyMs, setMockRouteFailure } from "@/lib/api-mock";
import { takeSignedInMark } from "@/lib/auth/landing";
import { challengeFor } from "@/lib/auth/pkce";

import { SignInCard } from "./sign-in-card";

const nav = vi.hoisted(() => ({ search: "" }));
vi.mock("next/navigation", () => ({
  useSearchParams: () => new URLSearchParams(nav.search),
}));

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
  // The mock's GET /v1/me always has a seeded session (T058 edge case
  // "already signed in"), so these tests force the signed-out case the
  // real T062 guard would see, to exercise the sign-in form itself.
  setMockRouteFailure("GET /v1/me", { status: 401, code: "no_session" });
});

describe("SignInCard (T058, FR-027)", () => {
  // v1-70 (2026-12-25) reverses 2026-12-17: the Google name is collected, and the subtitle says so (SignIn.dc.html:43).
  it.each(SUPPORTED_LOCALES)("the subtitle says we use the Google name and email, for %s", async (locale) => {
    render(<SignInCard locale={locale} />);
    // The subtitle element only (v1-30): a name elsewhere on the card is not what this test is about.
    const text = (await screen.findByText(t(locale, "account", "signIn.subtitle"))).textContent;
    expect(text).toMatch(/Google/);
    expect(text).toMatch(/\b(name|nombre|nome)\b/i);
    expect(text).toMatch(/\b(email|correo|e-mail)\b/i);
  });

  it.each(SUPPORTED_LOCALES)("renders the heading, Google button and consent links for %s", async (locale) => {
    render(<SignInCard locale={locale} />);
    expect(await screen.findByRole("heading", { level: 1 })).not.toBeNull();
    const googleButton = screen.getByRole("link", { name: /google/i });
    expect(googleButton.getAttribute("href")).toBe(`/${locale}/today`);
    const termsLink = screen.getByRole("link", { name: /^(terms|términos|termos)$/i });
    expect(termsLink.getAttribute("href")).toBe(`/${locale}/terms`);
    const privacyLink = screen.getByRole("link", { name: /privacy|privacidad|privacidade/i });
    expect(privacyLink.getAttribute("href")).toBe(`/${locale}/privacy`);
  });

  it("once hydrated, the Google link carries data-signs-in and following it marks the sign-in", async () => {
    render(<SignInCard locale="en" />);
    const googleButton = await screen.findByRole("link", { name: /google/i });
    await waitFor(() => {
      expect(googleButton.hasAttribute("data-signs-in")).toBe(true);
    });
    googleButton.addEventListener("click", (event) => {
      event.preventDefault();
    });
    fireEvent.click(googleButton);
    expect(takeSignedInMark()).toBe(true); // taken, so it cannot leak into the next test
  });

  it("the Google mark renders unaltered from public/third-party/google/", async () => {
    render(<SignInCard locale="en" />);
    await screen.findByRole("heading", { level: 1 });
    const mark = document.querySelector("img[src='/third-party/google/google-g.svg']");
    expect(mark).not.toBeNull();
  });

  it("keeps the button 48 px tall: a 22 px line, 12 px padding and a 1 px border, not text-base's 24 px line", async () => {
    render(<SignInCard locale="en" />);
    const googleButton = await screen.findByRole("link", { name: /google/i });
    expect(googleButton.className).toMatch(/\bmin-h-12\b/);
    expect(googleButton.className).toMatch(/\bpy-3\b/);
    expect(googleButton.className).toMatch(/\bleading-\[22px\]/);
  });

  it("keeps the button's own label off the fixed-light Google backdrop (review cycle 1, item 1: 1.10:1 in dark mode)", async () => {
    render(<SignInCard locale="en" />);
    const googleButton = await screen.findByRole("link", { name: /google/i });
    // `bg-google-surface` is fixed to the same light value in both themes; `text-text` is light in
    // dark mode (1.10:1 against it). The button's own classes must never
    // carry both together — only the wrapper around the mark may.
    expect(googleButton.className).not.toMatch(/\bbg-google-surface\b/);
    expect(googleButton.className).toMatch(/\btext-text\b/);
    const markWrapper = googleButton.querySelector("img")?.parentElement;
    expect(markWrapper?.className).toMatch(/\bbg-google-surface\b/);
  });
});

describe("SignInCard in real mode (hosted sign-in, authorization code with PKCE)", () => {
  const assign = vi.fn();
  const originalLocation = window.location;
  const fetchMock = vi.fn<typeof fetch>();

  beforeEach(() => {
    vi.stubEnv("NEXT_PUBLIC_API_MOCK", "0");
    vi.stubEnv("NEXT_PUBLIC_API_BASE_URL", "https://api.e2e.test");
    vi.stubEnv("NEXT_PUBLIC_COGNITO_DOMAIN", "auth.example.test");
    vi.stubEnv("NEXT_PUBLIC_COGNITO_CLIENT_ID", "exampleclientid");
    vi.stubEnv("NEXT_PUBLIC_SITE_URL", "https://e2e.test");
    // No token is stored, so the session call is a 401 and the visitor is signed out.
    fetchMock.mockImplementation(() =>
      Promise.resolve(new Response(JSON.stringify({ error: { code: "no_session", message: "no" } }), { status: 401 })),
    );
    vi.stubGlobal("fetch", fetchMock);
    assign.mockReset();
    sessionStorage.clear();
    nav.search = "";
    Object.defineProperty(window, "location", {
      configurable: true,
      value: { assign, replace: vi.fn(), pathname: "/en/sign-in", search: "" },
    });
  });

  afterEach(() => {
    Object.defineProperty(window, "location", { configurable: true, value: originalLocation });
    vi.unstubAllEnvs();
    vi.unstubAllGlobals();
  });

  // The card is inert until sign-in has had its chance to restore a stored session and hydrate; wait for that.
  async function clickGoogle(): Promise<void> {
    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalledWith("https://api.e2e.test/v1/me", expect.anything());
    });
    fireEvent.click(await screen.findByRole("button", { name: /google/i }));
  }

  it("shows a button, not a link to the return page", async () => {
    render(<SignInCard locale="en" />);
    expect(await screen.findByRole("button", { name: /google/i })).not.toBeNull();
    expect(screen.queryByRole("link", { name: /google/i })).toBeNull();
  });

  it("stores the verifier, state and return path under one key and goes to the hosted UI with an S256 challenge", async () => {
    nav.search = "return=/en/applications";
    render(<SignInCard locale="en" />);
    await clickGoogle();

    await waitFor(() => {
      expect(assign).toHaveBeenCalledTimes(1);
    });
    expect(sessionStorage).toHaveLength(1);
    const saved = JSON.parse(sessionStorage.getItem("techlatam.pending_sign_in") ?? "{}") as Record<string, string>;
    expect(saved).toMatchObject({ returnPath: "/en/applications", locale: "en" });

    const url = new URL(String(assign.mock.calls[0]?.[0]));
    expect(`${url.origin}${url.pathname}`).toBe("https://auth.example.test/oauth2/authorize");
    expect(url.search).toContain("scope=openid+email+profile");
    expect(url.searchParams.get("response_type")).toBe("code");
    expect(url.searchParams.get("client_id")).toBe("exampleclientid");
    expect(url.searchParams.get("redirect_uri")).toBe("https://e2e.test/auth/callback");
    expect(url.searchParams.get("identity_provider")).toBe("Google");
    expect(url.searchParams.get("state")).toBe(saved["state"]);
    expect(url.searchParams.get("code_challenge_method")).toBe("S256");
    expect(url.searchParams.get("code_challenge")).toBe(await challengeFor(saved["verifier"] ?? ""));
    expect(url.searchParams.get("code_challenge")).not.toBe(saved["verifier"]);
  });

  // v0-38: a refused session ends the hosted session, and Cognito's logout address cannot carry `?return=`, so the page
  // the person was on waits in sessionStorage, once.
  async function savedReturnPath(): Promise<string | undefined> {
    await clickGoogle();
    await waitFor(() => {
      expect(assign).toHaveBeenCalledTimes(1);
    });
    const saved = JSON.parse(sessionStorage.getItem("techlatam.pending_sign_in") ?? "{}") as Record<string, string>;
    return saved["returnPath"];
  }

  it("with no ?return=, returns to the page kept by the session-ending redirect, once", async () => {
    sessionStorage.setItem("techlatam.return_path", "/en/oauth?request=abc");
    render(<SignInCard locale="en" />);
    expect(await savedReturnPath()).toBe("/en/oauth?request=abc");
    expect(sessionStorage.getItem("techlatam.return_path")).toBeNull(); // one-shot
  });

  it("a ?return= in the address wins over the kept page", async () => {
    nav.search = "return=/en/applications";
    sessionStorage.setItem("techlatam.return_path", "/en/oauth?request=abc");
    render(<SignInCard locale="en" />);
    expect(await savedReturnPath()).toBe("/en/applications");
  });

  it.each(["//evil.example", "https://evil.example/", "/es/today"])(
    "does not follow the kept page %s: no open redirect after sign-in",
    async (kept) => {
      sessionStorage.setItem("techlatam.return_path", kept);
      render(<SignInCard locale="en" />);
      expect(await savedReturnPath()).toBe("/en/today");
    },
  );

  it("disables the button once clicked, so a second click cannot start another sign-in", async () => {
    render(<SignInCard locale="en" />);
    await clickGoogle();
    await waitFor(() => {
      expect(assign).toHaveBeenCalledTimes(1);
    });
    const button = screen.getByRole("button", { name: "Redirecting…" });
    expect((button as HTMLButtonElement).disabled).toBe(true);
    expect(button.getAttribute("aria-busy")).toBe("true");
    fireEvent.click(button);
    expect(assign).toHaveBeenCalledTimes(1);
  });

  it("keeps the pending sign-in when the signed-out session check answers 401 after the click (cold API)", async () => {
    let answer401: () => void = () => undefined;
    fetchMock.mockImplementation(
      () =>
        new Promise<Response>((resolve) => {
          answer401 = () => {
            resolve(new Response(JSON.stringify({ error: { code: "no_session", message: "no" } }), { status: 401 }));
          };
        }),
    );
    render(<SignInCard locale="en" />);
    await clickGoogle();
    await waitFor(() => {
      expect(assign).toHaveBeenCalledTimes(1);
    });
    const saved = sessionStorage.getItem("techlatam.pending_sign_in");
    expect(saved).not.toBeNull();
    answer401();
    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalled();
    });
    await new Promise((resolve) => setTimeout(resolve, 50));
    expect(sessionStorage.getItem("techlatam.pending_sign_in")).toBe(saved);
  });

  it("a second start within a minute reuses the pending state instead of overwriting it", async () => {
    render(<SignInCard locale="en" />);
    await clickGoogle();
    await waitFor(() => {
      expect(assign).toHaveBeenCalledTimes(1);
    });
    const first = sessionStorage.getItem("techlatam.pending_sign_in");
    cleanup();
    render(<SignInCard locale="en" />);
    await clickGoogle();
    await waitFor(() => {
      expect(assign).toHaveBeenCalledTimes(2);
    });
    expect(sessionStorage.getItem("techlatam.pending_sign_in")).toBe(first);
    const states = assign.mock.calls.map((c) => new URL(String(c[0])).searchParams.get("state"));
    expect(states[1]).toBe(states[0]);
  });

  it("starts afresh when the pending sign-in is over a minute old", async () => {
    const old = { verifier: "old-verifier", state: "old-state", returnPath: "/en/today", locale: "en" };
    sessionStorage.setItem("techlatam.pending_sign_in", JSON.stringify({ ...old, startedAt: Date.now() - 61_000 }));
    render(<SignInCard locale="en" />);
    await clickGoogle();
    await waitFor(() => {
      expect(assign).toHaveBeenCalledTimes(1);
    });
    expect(new URL(String(assign.mock.calls[0]?.[0])).searchParams.get("state")).not.toBe("old-state");
  });

  it.each(["https://evil.example/x", "//evil.example", "/es/today", "javascript:alert(1)"])(
    "does not save an off-site or other-language return path (%s)",
    async (ret) => {
      nav.search = `return=${encodeURIComponent(ret)}`;
      render(<SignInCard locale="en" />);
      await clickGoogle();
      await waitFor(() => {
        expect(assign).toHaveBeenCalled();
      });
      const saved = JSON.parse(sessionStorage.getItem("techlatam.pending_sign_in") ?? "{}") as Record<string, string>;
      expect(saved["returnPath"]).toBe("/en/today");
    },
  );

  it("says sign-in is not available, and does nothing on click, when the build lacks the sign-in settings", async () => {
    vi.stubEnv("NEXT_PUBLIC_COGNITO_DOMAIN", "");
    render(<SignInCard locale="en" />);
    const button = await screen.findByRole("button", { name: /google/i });
    const note = await screen.findByText(/isn't available/i);
    // No render has this state: it uses the warning pair from the design system, like the waitlist badge.
    expect(note.className).toContain("bg-warning-soft");
    expect(note.className).toContain("text-warning");
    expect((button as HTMLButtonElement).disabled).toBe(true);
    fireEvent.click(button);
    expect(assign).not.toHaveBeenCalled();
    expect(sessionStorage).toHaveLength(0);
  });

  it("says so when it cannot start (storage refused)", async () => {
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new Error("quota");
    });
    render(<SignInCard locale="en" />);
    await clickGoogle();
    const note = await screen.findByText(/couldn't start sign-in/i);
    expect(note.className).toContain("bg-danger-soft");
    expect(note.className).toContain("text-danger");
    expect(assign).not.toHaveBeenCalled();
    vi.restoreAllMocks();
  });
});
