"use client";

import { type AppSession, useAppSession } from "@/components/providers/session-context";
import { ProfileTabIcon } from "@/components/shell/icons";
import { PopoverMenu } from "@/components/shell/popover-menu";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import { type AccountMenuItem, accountMenuLinks } from "./nav-items";

/** The design's row in the account menu and the drawer: 44 px, radius 10, 15/500. */
const ITEM_CLASS = "flex min-h-11 w-full items-center rounded-[10px] px-3 text-left text-[15px] font-medium";

/**
 * The avatar's letter: the session carries an email and no name (the design
 * shows initials), so it is the first letter of the email. A name field on the
 * session is a backend gap, listed in the WP02 handover.
 */
export function initialOf(email: string | undefined): string {
  return (email ?? "").trim().charAt(0).toUpperCase();
}

/** The letter the avatars draw: the display hint's initial, else the email's first letter. */
export function sessionInitial(session: AppSession | undefined): string {
  return session?.identity.initial ?? initialOf(session?.identity.email);
}

/**
 * What an avatar circle holds, in the bar and in the phone drawer: the letter, or the neutral avatar (the tab bar's
 * profile icon) until there is one. CSS draws the hint's letter from the first paint (`html[data-initial]`) and hides
 * the icon; React drops the icon once it renders the initial.
 */
export function AvatarGlyph({ initial }: { readonly initial: string }): React.ReactElement {
  return (
    <>
      <span className="tl-avatar-initial">{initial}</span>
      {initial === "" && (
        <span className="tl-avatar-icon flex">
          <ProfileTabIcon />
        </span>
      )}
    </>
  );
}

/**
 * The button's name, from its content (WCAG 2.5.3, `nameWithVisibleText`): the avatar letter, then " — " and the
 * purpose. An `aria-label` cannot read the letter theme-init.js hands to CSS, so before hydration (when React does not
 * know the initial yet) the name would lack it; content can: the letter's `::before` is part of the name, and CSS draws
 * the separator only when a letter is shown (globals.css `.tl-avatar-sep`). After hydration React writes it.
 */
function AccountMenuName({
  initial,
  locale,
}: {
  readonly initial: string;
  readonly locale: Locale;
}): React.ReactElement {
  return (
    <span className="sr-only">
      <span className="tl-avatar-sep">{initial === "" ? "" : " — "}</span>
      {t(locale, "nav", "account.menuLabel")}
    </span>
  );
}

/**
 * The account menu (docs/design/pages/Today.dc.html): a 44 px round avatar
 * (`accentSoft` fill, `accentText` initial, 14/700) that opens a 260 px menu:
 * who is signed in, a separator, Settings / Privacy center / FAQ, a separator
 * and Sign out in `danger`. Language and theme are their own controls in the
 * bar, as in the design. The maintenance page passes its own `links` and `identity={false}` (no name or email line and
 * no separator under it, maintainer 2026-12-19); both default to the menu above.
 */
export function AccountMenu({
  locale,
  links = accountMenuLinks,
  identity = true,
}: {
  readonly locale: Locale;
  readonly links?: (locale: Locale, role: "user" | "admin") => AccountMenuItem[];
  readonly identity?: boolean;
}): React.ReactElement {
  const { session, signOut } = useAppSession();
  const initial = sessionInitial(session);
  return (
    <PopoverMenu
      role="menu"
      panelLabel={t(locale, "nav", "account.accountLabel")}
      triggerClassName="flex h-11 w-11 items-center justify-center rounded-full bg-accent-soft text-sm font-bold text-accent-text"
      triggerData={{ "data-account-menu": "" }}
      panelClassName="absolute top-[54px] right-0 z-[60] w-[260px] rounded-[14px] border border-border bg-surface p-1.5 shadow-menu"
      triggerContent={
        <>
          <AvatarGlyph initial={initial} />
          <AccountMenuName initial={initial} locale={locale} />
        </>
      }
    >
      {() => (
        <>
          {identity && (
            <>
              <div className="flex flex-col gap-0.5 px-3 pt-2.5 pb-2">
                <span className="text-[13px] break-all text-muted">{session?.identity.email}</span>
              </div>
              <div role="separator" className="mx-1 mt-1 mb-1.5 h-px bg-border" />
            </>
          )}
          {links(locale, session?.role ?? "user").map((item) => (
            <a key={item.key} role="menuitem" href={item.href} className={`${ITEM_CLASS} text-text`}>
              {item.label}
            </a>
          ))}
          <div role="separator" className="mx-1 my-1.5 h-px bg-border" />
          <button type="button" role="menuitem" onClick={signOut} className={`${ITEM_CLASS} text-danger`}>
            {t(locale, "account", "accountMenu.signOut")}
          </button>
        </>
      )}
    </PopoverMenu>
  );
}
