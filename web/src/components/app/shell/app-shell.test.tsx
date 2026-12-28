process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { AppSession, SessionContextValue } from "@/components/providers/session-provider";
import { SessionContext } from "@/components/providers/session-provider";
import { apiClient, ApiError } from "@/lib/api-client";
import { SESSIONS } from "@/lib/api-mock/fixtures/users";
import { markSignedIn } from "@/lib/auth/landing";
import { keys } from "@/lib/queries/keys";
import type { components } from "@/types/api";

import { AppShell } from "./app-shell";
import { drawerMenuLinks } from "./nav-items";

type Session = components["schemas"]["Session"];

const route = vi.hoisted(() => ({ pathname: "/en/today" }));

vi.mock("next/navigation", () => ({
  usePathname: () => route.pathname,
  useRouter: () => ({ push: vi.fn() }),
  useSearchParams: () => new URLSearchParams(),
}));

function sessionValue(session: AppSession): SessionContextValue {
  return { session, isLoading: false, error: undefined, signOut: vi.fn() };
}

function renderShell(session: AppSession) {
  const client = new QueryClient();
  return render(
    <QueryClientProvider client={client}>
      <SessionContext.Provider value={sessionValue(session)}>
        <AppShell locale="en">
          <div>page content</div>
        </AppShell>
      </SessionContext.Provider>
    </QueryClientProvider>,
  );
}

async function visibleNavigation() {
  const header = screen.getByRole("navigation", { name: "Main" });
  const tabBar = screen.getByRole("navigation", { name: "Primary" });
  const headerLinks = within(header)
    .getAllByRole("link")
    .map((el) => ({ text: el.textContent, href: el.getAttribute("href") }));
  const tabItems = within(tabBar)
    .getAllByRole("link")
    .map((el) => ({ text: el.textContent, href: el.getAttribute("href") }));
  // FR-003: the tab bar has links only; the header's Menu button is the one way to the phone menu.
  const tabBarButtons = within(tabBar).queryAllByRole("button").length;

  // Open the account menu and the phone menu panel too — "page content"
  // under both roles, not just the two navs (T063 step 2: "extend it to
  // page content ... no additional controls").
  const user = userEvent.setup();
  await user.click(screen.getByRole("button", { name: /^A\s*—\s*Account menu$/ }));
  const accountMenuItems = screen.getAllByRole("menuitem").map((el) => el.textContent);

  return { headerLinks, tabItems, tabBarButtons, accountMenuItems };
}

beforeEach(() => {
  // DevRoleSwitch (rendered inside AppShell) is NODE_ENV-gated;
  // `vi.stubEnv` rather than a direct assignment, since Next's type
  // augmentation marks NODE_ENV as a readonly literal.
  vi.stubEnv("NODE_ENV", "test");
});

afterEach(() => {
  vi.unstubAllEnvs();
});

const userSession: AppSession = { identity: { id: SESSIONS.user.id, email: SESSIONS.user.email }, role: "user" };
const adminSession: AppSession = { identity: { id: SESSIONS.admin.id, email: SESSIONS.admin.email }, role: "admin" };

/**
 * FR-053, v0-21: the header links, the tab bar and the account menu are the same for a user and an admin except for
 * one item, "Admin (admins only)", in the account menu. The positive control proves the two sessions differ.
 */
describe("AppShell navigation for a user session and an admin session", () => {
  it("positive control: the two sessions used below really do carry different roles", () => {
    expect(userSession.role).toBe("user");
    expect(adminSession.role).toBe("admin");
  });

  it("header nav and tab bar are identical; the account menu differs by exactly the Admin item", async () => {
    const userRender = renderShell(userSession);
    const underUser = await visibleNavigation();
    userRender.unmount();

    const adminRender = renderShell(adminSession);
    const underAdmin = await visibleNavigation();
    adminRender.unmount();

    expect(underAdmin.headerLinks).toStrictEqual(underUser.headerLinks);
    expect(underAdmin.tabItems).toStrictEqual(underUser.tabItems);
    expect(underUser.tabBarButtons).toBe(0);
    expect(underAdmin.tabBarButtons).toBe(0);
    expect(underUser.headerLinks.map((item) => item.text)).toStrictEqual([
      "Today",
      "My applications",
      "Profile",
      "Connect your AI",
    ]);
    expect(underUser.tabItems.map((item) => item.text)).toStrictEqual([
      "Today",
      "Applications",
      "Profile",
      "Connect AI",
    ]);

    // Pinned to the design's account-menu items so this is a real assertion, not an empty-array coincidence.
    expect(underUser.accountMenuItems).toStrictEqual(["Settings", "Privacy center", "FAQ", "Sign out"]);
    expect(underAdmin.accountMenuItems).toStrictEqual([
      "Settings",
      "Privacy center",
      "FAQ",
      "Admin (admins only)",
      "Sign out",
    ]);
  });

  it("the phone drawer shows the Admin item to an admin and never to a user", async () => {
    for (const [session, expected] of [
      [userSession, false],
      [adminSession, true],
    ] as const) {
      const view = renderShell(session);
      await userEvent.setup().click(screen.getByRole("button", { name: "Open menu" }));
      const drawer = await screen.findByRole("dialog");
      expect(within(drawer).queryByRole("link", { name: "Admin (admins only)" }) !== null).toBe(expected);
      view.unmount();
    }
  });

  // FR-004, positive control: nothing the removed Menu tab opened is lost; the header Menu opens the same panel.
  it.each([
    ["user", userSession],
    ["admin", adminSession],
  ] as const)("the header Menu button opens every drawer item, and Sign out, for a %s", async (role, session) => {
    const view = renderShell(session);
    await userEvent.setup().click(screen.getByRole("button", { name: "Open menu" }));
    const drawer = await screen.findByRole("dialog");
    const expected = drawerMenuLinks("en", role).map((item) => item.label);
    expect(expected.length).toBeGreaterThanOrEqual(4);
    for (const label of expected) within(drawer).getByRole("link", { name: label });
    within(drawer).getByRole("button", { name: "Sign out" });
    view.unmount();
  });
});

describe("AppShell when the service is paused (503 service_paused)", () => {
  let replace: ReturnType<typeof vi.fn>;
  beforeEach(() => {
    replace = vi.fn();
    vi.stubGlobal("location", { replace });
  });
  afterEach(() => {
    vi.unstubAllGlobals();
    route.pathname = "/en/today";
  });

  async function failWith(error: ApiError, via: "query" | "mutation" = "query"): Promise<void> {
    const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <SessionContext.Provider value={sessionValue(userSession)}>
          <AppShell locale="es">
            <div>page content</div>
          </AppShell>
        </SessionContext.Provider>
      </QueryClientProvider>,
    );
    const failing = (): Promise<never> => Promise.reject(error);
    if (via === "mutation") {
      await client
        .getMutationCache()
        .build(client, { mutationFn: failing })
        .execute(undefined)
        .catch(() => undefined);
      return;
    }
    await client.query({ queryKey: ["any", "request"], queryFn: failing }).catch(() => undefined);
  }

  it("a request that fails with 503 service_paused sends the browser to the maintenance page", async () => {
    await failWith(new ApiError(503, "service_paused", "paused"));
    await waitFor(() => {
      expect(replace).toHaveBeenCalledWith("/es/maintenance");
    });
  });

  it("a mutation that fails with 503 service_paused sends the browser to the maintenance page too", async () => {
    await failWith(new ApiError(503, "service_paused", "paused"), "mutation");
    await waitFor(() => {
      expect(replace).toHaveBeenCalledWith("/es/maintenance");
    });
  });

  it("the Privacy center stays where it is: its withdrawals work, its grants answer in place (v1-46)", async () => {
    route.pathname = "/es/privacy-center";
    await failWith(new ApiError(503, "service_paused", "paused"));
    await failWith(new ApiError(503, "service_paused", "paused"), "mutation");
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(replace).not.toHaveBeenCalled();
  });

  it("any other 503 stays where it is", async () => {
    await failWith(new ApiError(503, "unavailable", "down"));
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(replace).not.toHaveBeenCalled();
  });
});

// v1-76: the sign-in landing reads the stored profile only for an account whose profile is incomplete.
describe("AppShell sign-in landing and the profile read", () => {
  let replace: ReturnType<typeof vi.fn>;
  beforeEach(() => {
    replace = vi.fn();
    vi.stubGlobal("location", { replace });
    markSignedIn();
  });
  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
    window.sessionStorage.clear();
  });

  function renderLanding(onboarding: Session["onboarding"]) {
    const client = new QueryClient({ defaultOptions: { queries: { retry: false, staleTime: 60_000 } } });
    client.setQueryData(keys.me.session(), { ...SESSIONS.user, onboarding });
    const request = vi.spyOn(apiClient, "request");
    render(
      <QueryClientProvider client={client}>
        <SessionContext.Provider value={sessionValue(userSession)}>
          <AppShell locale="en">
            <div>page content</div>
          </AppShell>
        </SessionContext.Provider>
      </QueryClientProvider>,
    );
    return request;
  }

  it("an incomplete profile is read, and a fresh sign-in is still sent to the first incomplete step", async () => {
    const request = renderLanding({
      has_preferences: false,
      has_profile: false,
      profile_complete: false,
      profile_source: null,
    });
    await waitFor(() => {
      expect(replace).toHaveBeenCalledWith("/en/onboarding");
    });
    expect(request.mock.calls.some(([path]) => path === "/v1/me/profile")).toBe(true);
  });

  it("a complete profile is never read, and the page shows at once", async () => {
    const request = renderLanding({
      has_preferences: true,
      has_profile: true,
      profile_complete: true,
      profile_source: "form",
    });
    await screen.findByText("page content");
    expect(replace).not.toHaveBeenCalled();
    expect(request.mock.calls.some(([path]) => path === "/v1/me/profile")).toBe(false);
  });
});
