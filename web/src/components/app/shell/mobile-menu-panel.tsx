"use client";

import { usePathname } from "next/navigation";
import { Suspense } from "react";

import { useAppSession } from "@/components/providers/session-context";
import { LanguageSelect } from "@/components/shell/language-select";
import { DRAWER_LINK_CLASS, ShellDrawer } from "@/components/shell/shell-drawer";
import { ThemeToggle } from "@/components/shell/theme-toggle";
import { t } from "@/i18n/dictionaries";
import { type Locale, localePath } from "@/i18n/locales";

import { AvatarGlyph, IdentityLines, sessionInitial } from "./account-menu";
import { drawerMenuLinks } from "./nav-items";

/**
 * The phone drawer of the signed-in shell (docs/design/pages/Today.dc.html
 * `menuOpen`): the logo and a close button, who is signed in, Settings /
 * Privacy center / FAQ, a separator and Sign out in `danger`, then the language
 * select and the theme toggle. Opened by the bar's menu button and by the tab
 * bar's fifth tab. Radix supplies the focus trap, Escape and focus return.
 */
export function MobileMenuPanel({
  locale,
  open,
  onOpenChange,
}: {
  readonly locale: Locale;
  readonly open: boolean;
  readonly onOpenChange: (open: boolean) => void;
}): React.ReactElement {
  const { session, signOut } = useAppSession();
  const role = session?.role ?? "user";
  const pathname = usePathname();

  return (
    <ShellDrawer
      locale={locale}
      open={open}
      onOpenChange={onOpenChange}
      homeHref={localePath(locale)}
      homeLabel={t(locale, "nav", "home")}
    >
      <div className="flex items-center gap-3 px-1 pt-1 pb-3">
        <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-full bg-accent-soft font-bold text-accent-text">
          <AvatarGlyph initial={sessionInitial(session)} />
        </span>
        <div className="flex min-w-0 flex-col">
          <IdentityLines name={session?.identity.name} email={session?.identity.email} />
        </div>
      </div>
      <nav aria-label={t(locale, "nav", "header.menuLabel")} className="flex flex-col gap-0.5">
        {drawerMenuLinks(locale, role, pathname).map((item) => (
          <a
            key={item.key}
            href={item.href}
            onClick={() => {
              onOpenChange(false);
            }}
            className={`${DRAWER_LINK_CLASS} text-text`}
          >
            {item.label}
          </a>
        ))}
        <div role="separator" className="mx-1 my-1.5 h-px bg-border" />
        <button
          type="button"
          onClick={() => {
            onOpenChange(false);
            signOut();
          }}
          className={`${DRAWER_LINK_CLASS} w-full text-left text-danger`}
        >
          {t(locale, "account", "accountMenu.signOut")}
        </button>
      </nav>
      <div className="mt-2 flex items-center gap-2 border-t border-border px-1 pt-3">
        <Suspense fallback={null}>
          <LanguageSelect locale={locale} />
        </Suspense>
        <ThemeToggle locale={locale} />
      </div>
    </ShellDrawer>
  );
}
