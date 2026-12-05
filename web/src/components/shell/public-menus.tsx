"use client";

import type { NavItem } from "@/components/public/header-nav";
import { SessionLink } from "@/components/public/session-link";
import { t } from "@/i18n/dictionaries";
import { type Locale, localePath } from "@/i18n/locales";

import { LanguageSelect } from "./language-select";
import { DRAWER_LINK_CLASS, ShellDrawer } from "./shell-drawer";
import { ThemeToggle } from "./theme-toggle";

interface MenuProps {
  readonly locale: Locale;
  readonly items: readonly NavItem[];
  readonly onClose: () => void;
}

/**
 * The phone menu of every public page except the landing
 * (docs/design/pages/NotFound.dc.html `menuOpen`): a drawer with the logo and a
 * close button, the nav links and Sources, the language select with the theme
 * button, and a full Sign in button (Today when signed in).
 */
export function PublicDrawer({
  locale,
  items,
  open,
  onClose,
}: MenuProps & { readonly open: boolean }): React.ReactElement {
  const root = localePath(locale);
  return (
    <ShellDrawer
      locale={locale}
      open={open}
      onOpenChange={(next) => {
        if (!next) {
          onClose();
        }
      }}
      homeHref={root}
      homeLabel={t(locale, "nav", "home")}
    >
      <nav aria-label={t(locale, "nav", "header.menuLabel")} className="flex flex-col gap-0.5">
        {[
          ...items.map((item) => ({
            key: item.key,
            href: item.href,
            label: t(locale, "nav", `header.${item.labelKey}`),
          })),
          { key: "sources", href: `${root}/sources`, label: t(locale, "nav", "footer.sources") },
        ].map((link) => (
          <a key={link.key} href={link.href} onClick={onClose} className={`${DRAWER_LINK_CLASS} text-text`}>
            {link.label}
          </a>
        ))}
      </nav>
      <div className="mt-2 flex items-center gap-2 border-t border-border px-1 pt-3">
        <LanguageSelect locale={locale} />
        <ThemeToggle locale={locale} />
      </div>
      <div className="px-1 pt-3">
        <SessionLink
          locale={locale}
          className="inline-flex min-h-12 items-center justify-center gap-2 rounded-[12px] border border-accent bg-accent px-5 py-[13px] text-[15px] font-semibold whitespace-nowrap text-on-accent"
        />
      </div>
    </ShellDrawer>
  );
}

/**
 * The landing's own phone menu (docs/design/pages/Main.dc.html): not a drawer
 * but a panel under the bar: the nav links at 17/500 with a `line` rule under
 * each, then the language select with its label.
 */
export function LandingMenu({ locale, items, onClose }: MenuProps): React.ReactElement {
  return (
    <nav
      aria-label={t(locale, "nav", "header.menuLabel")}
      className="flex flex-col border-t border-border px-5 pt-2 pb-4 text-[17px] font-medium"
    >
      {items.map((item) => (
        <a key={item.key} href={item.href} onClick={onClose} className="border-b border-border py-3.5 text-text">
          {t(locale, "nav", `header.${item.labelKey}`)}
        </a>
      ))}
      <div className="flex items-center gap-2.5 pt-3.5 font-normal">
        <LanguageSelect locale={locale} visibleLabel />
      </div>
    </nav>
  );
}
