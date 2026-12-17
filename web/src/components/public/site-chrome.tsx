"use client";

import { usePathname } from "next/navigation";
import { useState } from "react";

import type { Locale } from "@/i18n/locales";

import { PublicFooter } from "./footer";
import { PublicHeader } from "./header";
import { isLandingPath } from "./header-nav";
import { usePublicSession } from "./public-session";
import { SignedInHeader, SignedInTabBar } from "./signed-in-chrome";

/**
 * Every public page's frame: the header, the page, the footer. Both headers are in the page as built (v1-27,
 * maintainer, 2026-12-16): the public one (`tl-when-out`) and the app's own header, phone menu and tab bar
 * (`tl-when-in`, maintainer 2026-12-05: the same header as the app on every public page). CSS shows the app's from the
 * first paint when theme-init.js found a stored session (`<html data-session>`), the public one otherwise and with
 * scripts off; the page's code then keeps the same boxes, and removes the mark only when the session turns out expired
 * (usePublicSession), the one swap. The state read here only feeds the app header its session (the avatar's letter and
 * the account menu), so the server and the first client render are the same tree.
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
  // The landing's header (Main.dc.html) is 14 px top and bottom and 24 px at the sides at every width; every other
  // public page's is 12 px on a phone with 16 px at the sides. Today.dc.html's phone bar is 12 px by 16 px, so on the
  // landing alone the signed-in bar takes the landing's (maintainer, 2026-12-16), and the logo does not move. `px-6`
  // sits after the app bar's own `px-4` in the generated CSS (same property, larger value), so it wins up to 640 px.
  const barClassName = isLandingPath(pathname, locale) ? "px-6 py-3.5" : "py-3 min-[641px]:py-3.5";

  return (
    <div className="flex min-h-screen flex-col bg-bg text-text">
      <PublicHeader locale={locale} className="tl-when-out" />
      <SignedInHeader
        locale={locale}
        session={state.status === "in" ? state.session : undefined}
        menuOpen={menuOpen}
        setMenuOpen={setMenuOpen}
        barClassName={barClassName}
      />
      <main id="main-content" className="flex-1">
        {children}
      </main>
      <PublicFooter locale={locale} />
      <SignedInTabBar locale={locale} />
    </div>
  );
}
