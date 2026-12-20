process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { AppShell } from "@/components/app/shell/app-shell";
import { MinimalHeader } from "@/components/app/shell/minimal-header";
import { type AppSession, SessionContext } from "@/components/providers/session-provider";
import { PublicFooter } from "@/components/public/footer";
import { PublicHeader } from "@/components/public/header";
import { t } from "@/i18n/dictionaries";
import { type Locale, localeNativeName, SUPPORTED_LOCALES } from "@/i18n/locales";

import { nameWithVisibleText } from "./accessible-name";

// WCAG 2.5.3 Label in Name (level A), the maintainer's ruling: a shell control
// that shows text has an accessible name that starts with that text. The
// icon-only controls (theme toggle, menu button, close) show no text, so the
// rule does not apply to them.
const usePathname = vi.fn<() => string>(() => "/en/sources");
vi.mock("next/navigation", () => ({
  usePathname: () => usePathname(),
  useRouter: () => ({ push: vi.fn() }),
  useSearchParams: () => new URLSearchParams(),
}));

afterEach(() => {
  usePathname.mockReturnValue("/en/sources");
  window.localStorage.clear();
});

const session: AppSession = { identity: { id: "u1", email: "ana@example.test" }, role: "user" };

const ROLES = ["button", "link", "option", "menuitem", "tab"] as const;

function visibleText(el: Element): string {
  const copy = el.cloneNode(true) as Element;
  copy.querySelectorAll("svg, [aria-hidden='true'], .sr-only").forEach((hidden) => {
    hidden.remove();
  });
  return copy.textContent.replace(/\s+/g, " ").trim();
}

/** Every control on screen that shows text, and the ones whose name does not start with it. */
function audit(): { checked: string[]; offenders: string[] } {
  const checked: string[] = [];
  const offenders: string[] = [];
  for (const role of ROLES) {
    screen.queryAllByRole(role, {
      name: (name, el) => {
        const shown = visibleText(el);
        if (shown !== "") {
          checked.push(`${role}: ${name}`);
          // Case does not count (speech input matches words, not capitals): the lowercase wordmark "techlatam"
          // is named "techlatam home" (maintainer, 2026-12-05).
          if (!name.toLowerCase().startsWith(shown.toLowerCase())) {
            offenders.push(`${role}: name "${name}" does not start with visible "${shown}"`);
          }
        }
        return false;
      },
    });
  }
  return { checked, offenders };
}

/** The account button's name comes from its content (the letter, then a visually hidden "— purpose"); jsdom joins the
 * pieces without the spaces a browser keeps, so the match is on the words and the dash. */
function accountName(locale: Locale): RegExp {
  // eslint-disable-next-line security/detect-non-literal-regexp -- the label is one of our own locale strings, no input
  return new RegExp(`^A\\s*—\\s*${t(locale, "nav", "account.menuLabel")}$`);
}

function withSession(children: React.ReactNode): React.ReactElement {
  return (
    <QueryClientProvider client={new QueryClient()}>
      <SessionContext.Provider value={{ session, isLoading: false, error: undefined, signOut: vi.fn() }}>
        {children}
      </SessionContext.Provider>
    </QueryClientProvider>
  );
}

describe.each(SUPPORTED_LOCALES)("shell controls: the name starts with the visible text (%s)", (locale) => {
  const base = `/${locale}`;

  it("public header, language list, drawer and footer", async () => {
    for (const path of [`${base}/sources`, base]) {
      usePathname.mockReturnValue(path);
      const view = render(
        <>
          <PublicHeader locale={locale} />
          <PublicFooter locale={locale} />
        </>,
      );
      const user = userEvent.setup();
      const purpose = t(locale, "common", "localeMenu.label");
      await user.click(screen.getByRole("button", { name: nameWithVisibleText(localeNativeName(locale), purpose) }));
      const { checked, offenders } = audit();
      expect(offenders).toEqual([]);
      expect(checked.some((c) => c.includes(` — ${t(locale, "common", "localeMenu.label")}`))).toBe(true);
      // Radix renders a closed drawer's content only once opened. The landing renders two
      // "Open menu" buttons (bar and 820 px menu); either opens it. The open drawer hides the
      // page behind it, so this second audit covers the drawer alone.
      await user.keyboard("{Escape}");
      for (const menuButton of screen
        .getAllByRole("button", { name: t(locale, "nav", "header.openMenu") })
        .slice(0, 1)) {
        await user.click(menuButton);
      }
      const drawer = audit();
      expect(drawer.offenders).toEqual([]);
      // Every page but the landing opens the drawer; the landing opens an inline menu.
      expect(screen.queryByRole("dialog") !== null).toBe(path !== base);
      expect(drawer.checked).toContain(`link: ${t(locale, "nav", "home")}`);
      view.unmount();
    }
  });

  it("app header, account menu, drawer and tab bar", async () => {
    usePathname.mockReturnValue(`${base}/today`);
    render(
      withSession(
        <AppShell locale={locale}>
          <div>page content</div>
        </AppShell>,
      ),
    );
    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: accountName(locale) }));
    const { checked, offenders } = audit();
    expect(offenders).toEqual([]);
    // The phone tab bar has links only: one of them was audited.
    expect(checked).toContain(`link: ${t(locale, "account", "tabBar.applications")}`);
    // Radix renders a closed drawer's content only once opened: open it and audit it too. The header's Menu button
    // (icon only, named "Open menu") opens it.
    const menuButton = t(locale, "nav", "header.openMenu");
    await user.keyboard("{Escape}");
    await user.click(screen.getByRole("button", { name: menuButton }));
    const drawer = audit();
    expect(drawer.offenders).toEqual([]);
    expect(screen.getByRole("dialog")).toBeDefined();
    expect(drawer.checked).toContain(`link: ${t(locale, "nav", "home")}`);
  });

  it("minimal header and its account menu", async () => {
    // The minimal header reads the browser's saved sign-in (no API): seed both halves of it.
    window.localStorage.setItem("techlatam.refresh_token", "refresh-token");
    window.localStorage.setItem("techlatam.session_hint", '{"signedIn":true,"initial":"A","role":"user"}');
    render(<MinimalHeader locale={locale} />);
    await userEvent.setup().click(await screen.findByRole("button", { name: accountName(locale) }));
    expect(audit().offenders).toEqual([]);
  });
});
