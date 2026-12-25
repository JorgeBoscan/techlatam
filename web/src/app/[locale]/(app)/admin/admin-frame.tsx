import type { ReactElement, ReactNode } from "react";

import { LoadingBody } from "@/components/app/shell/page-loading";
import { t } from "@/i18n/dictionaries";
import { type Locale, localePath } from "@/i18n/locales";

import { H1, HEADER_ROW, HeaderPairSpace } from "./admin-card";

type AdminPage = "overview" | "usage" | "users" | "sources" | "reports" | "reviews";

/**
 * The admin menu's links, in the render's order (Admin.dc.html `nav aria-label="Admin"`). Only the pages that exist are
 * linked: each of the design's other admin pages joins this list when it ships.
 */
const PAGES: readonly {
  readonly page: AdminPage;
  readonly path: string;
  readonly label: "navOverview" | "navUsage" | "navUsers" | "navSources" | "navReports" | "navReviews";
}[] = [
  { page: "overview", path: "/admin", label: "navOverview" },
  { page: "usage", path: "/admin/usage", label: "navUsage" },
  { page: "users", path: "/admin/users", label: "navUsers" },
  { page: "sources", path: "/admin/sources", label: "navSources" },
  { page: "reports", path: "/admin/reports", label: "navReports" },
  { page: "reviews", path: "/admin/reviews", label: "navReviews" },
];

/**
 * The page column of every admin page (Admin.dc.html `main.tl-main`): 1200 px, padding 32 / 24 (24 / 16 on a phone), the
 * admin menu on the left (stacked above the page on a phone) and the page in a 20 px column. `current` is the page
 * the person is on.
 */
export function AdminFrame({
  locale,
  current,
  children,
}: {
  readonly locale: Locale;
  /** The page the person is on; none on a route the menu does not list. */
  readonly current?: AdminPage;
  readonly children: ReactNode;
}): ReactElement {
  return (
    <div className="mx-auto box-border w-full max-w-[1200px] px-4 py-6 min-[641px]:px-6 min-[641px]:py-8">
      <div className="flex flex-wrap items-start gap-8">
        <nav
          aria-label={t(locale, "admin", "navLabel")}
          className="flex max-w-[240px] flex-[1_1_200px] flex-col gap-0.5"
        >
          <div className="px-2.5 pb-2">
            <span className="text-[12px] font-bold tracking-[0.08em] text-accent-text uppercase">
              {t(locale, "admin", "navLabel")}
            </span>
          </div>
          {PAGES.map(({ page, path, label }) => (
            <a
              key={page}
              href={`${localePath(locale)}${path}`}
              {...(page === current ? { "aria-current": "page" as const } : {})}
              className={`flex min-h-11 items-center rounded-md px-2.5 text-[14px] no-underline ${page === current ? "bg-panel text-text" : "text-muted"}`}
            >
              {t(locale, "admin", label)}
            </a>
          ))}
        </nav>
        <div className="flex min-w-0 flex-[999_1_560px] flex-col gap-5">{children}</div>
      </div>
    </div>
  );
}

/** The menu entry whose page `pathname` is, if any: the lookup behind `current` for every shell drawn before its page. */
export function pageAt(locale: Locale, pathname: string): (typeof PAGES)[number] | undefined {
  const here = pathname.replace(/\/$/, "");
  return PAGES.find(({ path }) => here === `${localePath(locale)}${path}`);
}

/**
 * The admin shell while the session (or the second factor) is still being read (v1-28): the menu with the current page
 * marked, its title and the loading line in the content column, so the first paint is the settled layout. No admin
 * data, no admin page: those mount only once the server has said who this is.
 */
export function AdminLoading({
  locale,
  pathname,
}: {
  readonly locale: Locale;
  readonly pathname: string;
}): ReactElement {
  const found = pageAt(locale, pathname);
  const title = found ? t(locale, "admin", found.label) : undefined;
  // The Overview's title shares its row with the status pair: the loading frame draws that row, the pair hidden.
  const header =
    found?.page === "overview" ? (
      <div className={HEADER_ROW}>
        <h1 className={H1}>{title}</h1>
        <HeaderPairSpace locale={locale} />
      </div>
    ) : undefined;
  return (
    <AdminFrame locale={locale} {...(found ? { current: found.page } : {})}>
      <LoadingBody locale={locale} title={title} titleClassName={H1} header={header} />
    </AdminFrame>
  );
}
