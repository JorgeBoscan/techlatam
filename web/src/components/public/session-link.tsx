"use client";

import { useEffect, useState } from "react";

import { cn } from "@/components/ui/cn";
import { t } from "@/i18n/dictionaries";
import { type Locale, localePath } from "@/i18n/locales";
import { hasStoredSession } from "@/lib/auth/stored-session";

/**
 * A public page's sign-in control: the header's Sign in (bar and phone menu) and the "Continue with Google" calls to
 * action. When this tab is signed in it links to Today instead, with its own label (maintainer, 2026-12-05; no render
 * shows the signed-in state). Signed out is what the static
 * page holds and what shows until the stored session is read after mount, so a signed-out visitor never sees the
 * other state. Both labels sit in the same grid cell, the hidden one keeping its room, so the button is the width of
 * the longer label in either state and nothing moves when the state resolves.
 */
export function SessionLink({
  locale,
  className,
  labels,
  icon,
}: {
  readonly locale: Locale;
  readonly className: string;
  /** The signed-out and signed-in labels; the header's Sign in and Today when not given. */
  readonly labels?: { readonly signedOut: string; readonly signedIn: string };
  /** Drawn before the label in both states (the hero's button). */
  readonly icon?: React.ReactNode;
}): React.ReactElement {
  const [signedIn, setSignedIn] = useState(false);
  useEffect(() => {
    setSignedIn(hasStoredSession());
  }, []);
  const root = localePath(locale);
  const label = (text: string, shown: boolean): React.ReactElement => (
    <span className={cn("[grid-area:1/1]", !shown && "invisible")} aria-hidden={!shown || undefined}>
      {text}
    </span>
  );
  return (
    <a href={signedIn ? `${root}/today` : `${root}/sign-in`} className={className}>
      {icon}
      {/* Beside an icon the label starts at the icon, as the signed-out one does; alone it is centered. */}
      <span className={cn("inline-grid", icon === undefined ? "justify-items-center" : "justify-items-start")}>
        {label(labels?.signedOut ?? t(locale, "nav", "header.signIn"), !signedIn)}
        {label(labels?.signedIn ?? t(locale, "account", "nav.today"), signedIn)}
      </span>
    </a>
  );
}
