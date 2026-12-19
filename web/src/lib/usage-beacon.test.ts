import { render } from "@testing-library/react";
import { createElement } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

import type { SessionContextValue } from "@/components/providers/session-provider";
import { SessionContext } from "@/components/providers/session-provider";
import type { components } from "@/types/api";

const request = vi.fn<(...args: unknown[]) => Promise<unknown>>();
vi.mock("@/lib/api-client", () => ({ apiClient: { request: (...args: unknown[]) => request(...args) } }));
vi.mock("next/navigation", () => ({ usePathname: () => "/en/today" }));

import { reportScreen, screenForPath, UsageBeacon } from "@/lib/usage-beacon";

afterEach(() => {
  request.mockReset();
  vi.restoreAllMocks();
});

describe("screenForPath", () => {
  it.each([
    ["/en/today", "today"],
    ["/es/jobs", "jobs"],
    ["/pt/jobs/abc", "job"],
    ["/en/applications", "applications"],
    ["/en/add-job", "add_job"],
    ["/en/ai-run", "ai_run"],
    ["/en/connect", "connect"],
    ["/en/profile", "profile"],
    ["/en/settings", "settings"],
    ["/en/onboarding", "onboarding"],
    ["/en/onboarding/preferences", "onboarding"],
    ["/en/oauth", "oauth_consent"],
    ["/en/privacy-center", "privacy"],
    ["/es/privacy-center/", "privacy"],
    ["/pt/privacy-center", "privacy"],
  ])("%s counts as %s", (path, screen) => {
    expect(screenForPath(path)).toBe(screen);
  });

  it.each(["/en/admin", "/en/admin/users", "/en", "/", "", "/en/toString", "/en/__proto__"])(
    "%s counts as nothing",
    (path) => {
      expect(screenForPath(path)).toBeUndefined();
    },
  );

  it("only ever returns a screen of the contract", () => {
    const valid: components["schemas"]["UsageScreen"][] = [
      "today",
      "jobs",
      "job",
      "applications",
      "add_job",
      "ai_run",
      "connect",
      "profile",
      "settings",
      "onboarding",
      "oauth_consent",
      "privacy",
    ];
    for (const path of ["/en/today", "/en/jobs/x", "/en/add-job", "/en/oauth", "/en/privacy-center"]) {
      expect(valid).toContain(screenForPath(path));
    }
  });
});

describe("reportScreen", () => {
  it("posts the screen once, with keepalive, through the API client", () => {
    request.mockResolvedValue(undefined);
    reportScreen("jobs");
    expect(request).toHaveBeenCalledExactlyOnceWith("/v1/usage/screen", "post", {
      body: { screen: "jobs" },
      keepalive: true,
    });
  });

  it("swallows a failure", async () => {
    request.mockRejectedValue(new Error("offline"));
    expect(() => {
      reportScreen("today");
    }).not.toThrow();
    await Promise.resolve();
  });

  it("touches no cookie and no browser storage", () => {
    request.mockResolvedValue(undefined);
    const cookie = vi.spyOn(document, "cookie", "set");
    const setItem = vi.spyOn(Storage.prototype, "setItem");
    const getItem = vi.spyOn(Storage.prototype, "getItem");
    reportScreen("profile");
    expect(cookie).not.toHaveBeenCalled();
    expect(setItem).not.toHaveBeenCalled();
    expect(getItem).not.toHaveBeenCalled();
  });
});

describe("UsageBeacon", () => {
  const signOut = vi.fn();
  const pending: SessionContextValue = { session: undefined, isLoading: true, error: undefined, signOut };
  const ready: SessionContextValue = {
    session: { identity: { subject: "u" }, role: "user" } as unknown as SessionContextValue["session"],
    isLoading: false,
    error: undefined,
    signOut,
  };
  const tree = (value: SessionContextValue): React.ReactElement =>
    createElement(SessionContext.Provider, { value }, createElement(UsageBeacon));

  it("sends nothing before the session exists and one view after", () => {
    request.mockResolvedValue(undefined);
    const { rerender } = render(tree(pending));
    expect(request).not.toHaveBeenCalled();
    rerender(tree(ready));
    expect(request).toHaveBeenCalledExactlyOnceWith("/v1/usage/screen", "post", {
      body: { screen: "today" },
      keepalive: true,
    });
  });
});
