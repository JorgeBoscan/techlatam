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
  /**
   * Drawn before the signed-out label only (the hero's sign-in mark belongs to the sign-in action, not to Today; the
   * icon set has no arrow). It stays in the signed-out cell, so the button keeps its size when signed in.
   */
  readonly icon?: React.ReactNode;
}): React.ReactElement {
  const [signedIn, setSignedIn] = useState(false);
  useEffect(() => {
    setSignedIn(hasStoredSession());
  }, []);
  const root = localePath(locale);
  const label = (content: React.ReactNode, shown: boolean): React.ReactElement => (
    <span
      className={cn("inline-flex items-center gap-2.5 [grid-area:1/1]", !shown && "invisible")}
      aria-hidden={!shown || undefined}
    >
      {content}
    </span>
  );
  return (
    <a href={signedIn ? `${root}/today` : `${root}/sign-in`} className={className}>
      <span className="inline-grid justify-items-center">
        {label(
          <>
            {icon}
            {labels?.signedOut ?? t(locale, "nav", "header.signIn")}
          </>,
          !signedIn,
        )}
        {label(labels?.signedIn ?? t(locale, "account", "nav.today"), signedIn)}
      </span>
    </a>
  );
}
