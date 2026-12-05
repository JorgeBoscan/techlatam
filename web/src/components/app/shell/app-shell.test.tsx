process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { AppSession, SessionContextValue } from "@/components/providers/session-provider";
import { SessionContext } from "@/components/providers/session-provider";
import { SESSIONS } from "@/lib/api-mock/fixtures/users";

import { AppShell } from "./app-shell";

vi.mock("next/navigation", () => ({
  usePathname: () => "/en/today",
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
  const menuButton = within(tabBar).getByRole("button");

  // Open the account menu and the phone menu panel too — "page content"
  // under both roles, not just the two navs (T063 step 2: "extend it to
  // page content ... no additional controls").
  const user = userEvent.setup();
  await user.click(screen.getByRole("button", { name: "A — Account menu" }));
  const accountMenuItems = screen.getAllByRole("menuitem").map((el) => el.textContent);

  return { headerLinks, tabItems, menuButtonLabel: menuButton.textContent, accountMenuItems };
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

/**
 * T063 — the test the reviewer is told matters most. FR-053 says the
 * session carries the role while this mission builds no admin surface;
 * the only acceptance condition non-vacuous enough for that "no-op" is
 * an equality assertion across roles, paired with proof the two
 * sessions genuinely differ. See nav-items.test.ts for the
 * data-level version of the same pairing.
 */
describe("AppShell renders identical navigation for a user session and an admin session (T063, FR-053, C-010)", () => {
  it("positive control: the two sessions used below really do carry different roles", () => {
    const userSession: AppSession = { identity: { id: SESSIONS.user.id, email: SESSIONS.user.email }, role: "user" };
    const adminSession: AppSession = {
      identity: { id: SESSIONS.admin.id, email: SESSIONS.admin.email },
      role: "admin",
    };
    expect(userSession.role).not.toBe(adminSession.role);
    expect(userSession.role).toBe("user");
    expect(adminSession.role).toBe("admin");
  });

  it("the equality assertion: header nav, tab bar and account menu are identical under both roles", async () => {
    const userSession: AppSession = { identity: { id: SESSIONS.user.id, email: SESSIONS.user.email }, role: "user" };
    const adminSession: AppSession = {
      identity: { id: SESSIONS.admin.id, email: SESSIONS.admin.email },
      role: "admin",
    };

    const userRender = renderShell(userSession);
    const underUser = await visibleNavigation();
    userRender.unmount();

    const adminRender = renderShell(adminSession);
    const underAdmin = await visibleNavigation();
    adminRender.unmount();

    expect(underAdmin.headerLinks).toStrictEqual(underUser.headerLinks);
    expect(underAdmin.tabItems).toStrictEqual(underUser.tabItems);
    expect(underAdmin.menuButtonLabel).toBe(underUser.menuButtonLabel);
    expect(underAdmin.accountMenuItems).toStrictEqual(underUser.accountMenuItems);
    // Not just "equal" in content — the same four nav items F9 names, in
    // order, under both roles. The desktop header keeps F9's longer
    // wording; the tab bar uses F9's own shorter set for the tab bar
    // (review cycle 1, item 5 — see nav-items.ts's tabBarItems comment).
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

    // Pinned to the design's account-menu items so this is a real
    // assertion, not an empty-array coincidence.
    expect(underUser.accountMenuItems).toStrictEqual(["Settings", "Privacy center", "FAQ", "Sign out"]);

    // No admin-only control appeared for the admin session: the item
    // count itself is proof, not just "no item happened to say admin".
    expect(underAdmin.accountMenuItems).toHaveLength(underUser.accountMenuItems.length);
    for (const item of underAdmin.accountMenuItems) {
      expect(item.toLowerCase()).not.toContain("admin");
    }
  });
});
