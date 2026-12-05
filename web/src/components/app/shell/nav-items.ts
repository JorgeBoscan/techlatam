import { t } from "@/i18n/dictionaries";
import { type Locale, localePath } from "@/i18n/locales";

/**
 * The signed-in nav item set (F9, T060/T061): Today, My applications,
 * Profile, Connect your AI — desktop header links and phone tab bar
 * share this one list (plus "Menu" on phones, added separately in
 * `tabBarItems`, since it opens a panel rather than navigating).
 *
 * Deliberately a pure function of `locale` only — **not** of role. FR-053
 * says the session carries the role while this mission builds no
 * admin-only item; the only way to prove that honestly is for nothing
 * here to ever read it. `nav-items.test.ts` renders this against both a
 * user and an admin session and asserts the two item sets are equal, with
 * a positive control that the two sessions really carry different roles.
 */
export interface NavItem {
  key: string;
  href: string;
  label: string;
}

export function navItems(locale: Locale): NavItem[] {
  const root = localePath(locale);
  return [
    { key: "today", href: `${root}/today`, label: t(locale, "account", "nav.today") },
    { key: "applications", href: `${root}/applications`, label: t(locale, "account", "nav.applications") },
    { key: "profile", href: `${root}/profile`, label: t(locale, "account", "nav.profile") },
    { key: "connectAi", href: `${root}/connect`, label: t(locale, "account", "nav.connectAi") },
  ];
}

/**
 * Whether an item is the current one. The job page and the onboarding steps are part of Today: JobDetail.dc.html and
 * the three Onboarding*.dc.html draw Today as the current item (2 px accent underline in the header, accent tab on a
 * phone) on those pages.
 */
export function isNavActive(pathname: string, locale: Locale, item: { key: string; href: string }): boolean {
  const under = (href: string): boolean => pathname === href || pathname.startsWith(`${href}/`);
  const root = localePath(locale);
  return under(item.href) || (item.key === "today" && (under(`${root}/jobs`) || under(`${root}/onboarding`)));
}

export interface TabBarItem extends Partial<NavItem> {
  key: string;
  label: string;
  /** Present for every item except "Menu", which opens the panel instead of navigating. */
  href?: string;
}

/**
 * F9's five phone tab-bar items, in order (T061). F9 names a shorter
 * label set for the tab bar than the desktop header uses for the same
 * two items (PRD line 189: header "My applications"/"Connect your AI"
 * vs. tab bar "Applications"/"Connect AI") — review cycle 1, item 5:
 * reusing the header's longer labels wrapped "Minhas candidaturas" onto
 * two lines at 360px in `pt`. "Today"/"Profile" are already short enough
 * to be identical in both places, so only the other two get their own
 * `tabBar.*` strings; the hrefs still come from `navItems` unchanged.
 */
export function tabBarItems(locale: Locale): TabBarItem[] {
  const shortLabels: Partial<Record<string, string>> = {
    applications: t(locale, "account", "tabBar.applications"),
    connectAi: t(locale, "account", "tabBar.connectAi"),
  };
  const items = navItems(locale).map((item) => ({
    ...item,
    label: shortLabels[item.key] ?? item.label,
  }));
  return [...items, { key: "menu", label: t(locale, "account", "tabBar.menu") }];
}

export interface AccountMenuItem {
  key: string;
  label: string;
  href: string;
}

/**
 * The account menu's links, in the design's order (Today.dc.html): Settings,
 * Privacy center, FAQ. Sign out is an action, not a link (account-menu.tsx).
 * Privacy center has no page of its own in this mission (only download and
 * delete ship, inside Settings): rather than omit the item or link a page that
 * doesn't exist, it points at Settings' data-rights section (documented
 * divergence). "Add a job" and "Admin (admins only)" are in the design too but
 * have no route yet, and the item set must not depend on the role
 * (nav-items.test.ts), so they are left out and listed as open in
 * docs/design/checklists/Shell.md.
 */
export function accountMenuLinks(locale: Locale): AccountMenuItem[] {
  const root = localePath(locale);
  return [
    { key: "settings", href: `${root}/settings`, label: t(locale, "account", "accountMenu.settings") },
    { key: "privacyCenter", href: `${root}/settings#data-rights`, label: t(locale, "nav", "account.privacyCenter") },
    { key: "faq", href: `${root}#faq`, label: t(locale, "nav", "header.faq") },
  ];
}
