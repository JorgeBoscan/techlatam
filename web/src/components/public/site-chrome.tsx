"use client";

import { usePathname } from "next/navigation";
import { lazy, Suspense, useState } from "react";

import type { Locale } from "@/i18n/locales";

import { PublicFooter } from "./footer";
import { PublicHeader } from "./header";
import { isLandingPath } from "./header-nav";
import { usePublicSession } from "./public-session";

const SignedInHeader = lazy(() => import("./signed-in-chrome").then((m) => ({ default: m.SignedInHeader })));
const SignedInTabBar = lazy(() => import("./signed-in-chrome").then((m) => ({ default: m.SignedInTabBar })));

/**
 * Every public page's frame: the header, the page, the footer. Signed out (the static page, and the default until the
 * session is read) it is the public header. For a signed-in visitor it is the app's own header, phone menu and tab bar
 * (maintainer, 2026-12-05: the same header as the app on every public page). While a stored session is being read the
 * public header keeps its place with its links and buttons hidden, so neither state flashes; the app header then takes
 * the public header's height, so nothing moves.
 */
export function SiteChrome({
  locale,
  children,
}: {
  readonly locale: Locale;
  readonly children: React.ReactNode;
}): React.ReactElement {
  const state = usePublicSession();
  const pathname = usePathname();
  const [menuOpen, setMenuOpen] = useState(false);
  const pending = <PublicHeader locale={locale} pending />;
  // The landing's header is 14 px top and bottom at every width; every other public page's, 12 px on a phone.
  const barClassName = isLandingPath(pathname, locale) ? "py-3.5" : "py-3 min-[641px]:py-3.5";

  return (
    <div className="flex min-h-screen flex-col bg-bg text-text">
      {state.status === "in" ? (
        <Suspense fallback={pending}>
          <SignedInHeader
            locale={locale}
            session={state.session}
            menuOpen={menuOpen}
            setMenuOpen={setMenuOpen}
            barClassName={barClassName}
          />
        </Suspense>
      ) : (
        <PublicHeader locale={locale} pending={state.status === "checking"} />
      )}
      <main id="main-content" className="flex-1">
        {children}
      </main>
      <PublicFooter locale={locale} />
      {state.status === "in" && (
        <Suspense fallback={null}>
          <SignedInTabBar locale={locale} menuOpen={menuOpen} setMenuOpen={setMenuOpen} />
        </Suspense>
      )}
    </div>
  );
}
