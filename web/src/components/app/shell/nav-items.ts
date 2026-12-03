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
 * Settings and Privacy centre (F9's account menu, minus Sign out, which
 * is an action rather than a link — see account-menu.tsx). Privacy
 * centre has no page of its own in this mission (only download and
 * delete ship, inside Settings, built by WP18): rather than omit the
 * item or link it to a page that doesn't exist, it points at Settings'
 * data-rights section — documented divergence, this WP's handover note.
 */
export function accountMenuLinks(locale: Locale): AccountMenuItem[] {
  const root = localePath(locale);
  return [
    { key: "settings", href: `${root}/settings`, label: t(locale, "account", "accountMenu.settings") },
    {
      key: "privacyCentre",
      href: `${root}/settings#data-rights`,
      label: t(locale, "account", "accountMenu.privacyCentre"),
    },
  ];
}
