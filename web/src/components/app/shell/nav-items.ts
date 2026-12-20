import { t } from "@/i18n/dictionaries";
import { type Locale, localePath } from "@/i18n/locales";

/**
 * The signed-in nav item set (F9, T060/T061): Today, My applications,
 * Profile, Connect your AI — desktop header links and phone tab bar
 * share this one list. On phones the header's Menu button opens everything else.
 *
 * A pure function of `locale` only, not of role: the header links and the tab bar are the same for everyone. The one
 * role-dependent item is "Admin (admins only)" in the account menu (`accountMenuLinks`); `nav-items.test.ts` asserts
 * the user and admin sets differ by exactly that item.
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
 * Whether an item is the current one. The job page is part of Today, as JobDetail.dc.html draws it (2 px accent
 * underline in the header, accent tab on a phone). The onboarding steps are part of Profile: they build the profile,
 * so the maintainer moved them there (2026-12-09, v0-29), departing from the three Onboarding*.dc.html, which draw Today. No tab is current on settings
 * or admin: the phone tab bar's Menu tab, which was, is gone (maintainer design decision, 2026-12-10, docs/DECISIONS.md).
 */
export function isNavActive(pathname: string, locale: Locale, item: { key: string; href: string }): boolean {
  const under = (href: string): boolean => pathname === href || pathname.startsWith(`${href}/`);
  const root = localePath(locale);
  return (
    under(item.href) ||
    (item.key === "today" && under(`${root}/jobs`)) ||
    (item.key === "profile" && under(`${root}/onboarding`))
  );
}

/**
 * The page's title where the route is known (its nav item, or the AI run), for the loading line a signed-in page shows
 * while the session loads (v1-28); `undefined` elsewhere, where the loading line stands alone.
 */
export function routeTitle(locale: Locale, pathname: string): string | undefined {
  const here = pathname.replace(/\/$/, "");
  // The route's own title only: the job page and the onboarding steps are under Today and Profile in the nav, not titled so.
  const item = navItems(locale).find((candidate) => here === candidate.href || here.startsWith(`${candidate.href}/`));
  if (item) return item.label;
  return here === `${localePath(locale)}/ai-run` ? t(locale, "ai-run", "title") : undefined;
}

/**
 * The phone tab-bar items, in order (T061): the four nav items. Menu is not one: the header's Menu button opens the same
 * panel (maintainer design decision, 2026-12-10; Today.dc.html still draws a fifth Menu tab). F9 names a shorter
 * label set for the tab bar than the desktop header uses for the same
 * two items (PRD line 189: header "My applications"/"Connect your AI"
 * vs. tab bar "Applications"/"Connect AI") — review cycle 1, item 5:
 * reusing the header's longer labels wrapped "Minhas candidaturas" onto
 * two lines at 360px in `pt`. "Today"/"Profile" are already short enough
 * to be identical in both places, so only the other two get their own
 * `tabBar.*` strings; the hrefs still come from `navItems` unchanged.
 */
export function tabBarItems(locale: Locale): NavItem[] {
  const shortLabels: Partial<Record<string, string>> = {
    applications: t(locale, "account", "tabBar.applications"),
    connectAi: t(locale, "account", "tabBar.connectAi"),
  };
  return navItems(locale).map((item) => ({ ...item, label: shortLabels[item.key] ?? item.label }));
}

export interface AccountMenuItem {
  key: string;
  label: string;
  href: string;
}

/**
 * The account menu's links, in the design's order (Today.dc.html): Settings,
 * Privacy center, FAQ, and for an admin "Admin (admins only)" (Admin.dc.html).
 * Sign out is an action, not a link (account-menu.tsx).
 * Privacy center is its own page, `/privacy-center` (Privacy.dc.html, v1-33); older links to
 * `/settings#data-rights` still land on Settings' Privacy card, which links on to it. The Admin
 * item is a convenience, never the guard: the API refuses a user on every
 * `/v1/admin/*` call. It goes to the overview; the other admin pages built are reached from the admin side nav.
 */
export function accountMenuLinks(locale: Locale, role: "user" | "admin"): AccountMenuItem[] {
  const root = localePath(locale);
  const links = [
    { key: "settings", href: `${root}/settings`, label: t(locale, "account", "accountMenu.settings") },
    { key: "privacyCenter", href: `${root}/privacy-center`, label: t(locale, "nav", "account.privacyCenter") },
    { key: "faq", href: `${root}#faq`, label: t(locale, "nav", "header.faq") },
  ];
  if (role === "admin") links.push({ key: "admin", href: `${root}/admin`, label: t(locale, "nav", "account.admin") });
  return links;
}

/**
 * The maintenance page's menu links: the account menu's without FAQ, which is a landing-page anchor and does nothing while
 * the service is paused. PRD line 382 names Settings, Privacy center and Sign out; Admin stays for an admin because the
 * kill switch's allowlist (`internal/httpapi/killswitch.go`) keeps the admin routes open while paused.
 */
export function maintenanceMenuLinks(locale: Locale, role: "user" | "admin"): AccountMenuItem[] {
  return accountMenuLinks(locale, role).filter((item) => item.key !== "faq");
}

/**
 * The phone drawer's links: the account menu's plus "Add a job" after Privacy center, as Today.dc.html's drawer draws
 * it (the account dropdown on desktop does not have it: the page's own button is there). The link says which page
 * the drawer was opened on (`pathname`), so closing the dialog returns there: Applications, else Today.
 */
export function drawerMenuLinks(locale: Locale, role: "user" | "admin", pathname = ""): AccountMenuItem[] {
  const links = accountMenuLinks(locale, role);
  const applications = { key: "applications", href: `${localePath(locale)}/applications` };
  const from = isNavActive(pathname, locale, applications) ? "applications" : "today";
  const addJob = {
    key: "addJob",
    href: `${localePath(locale)}/add-job?from=${from}`,
    label: t(locale, "add-job", "entry.menu"),
  };
  const at = links.findIndex((item) => item.key === "privacyCenter") + 1;
  return [...links.slice(0, at), addJob, ...links.slice(at)];
}
