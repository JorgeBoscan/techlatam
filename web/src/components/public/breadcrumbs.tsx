import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

export interface BreadcrumbItem {
  /** Visible label for this level. */
  label: string;
  /** Target of this level, or `undefined` for the current page (not a link). */
  href?: string;
}

/**
 * Breadcrumb trail (F9, T034). Takes an explicit trail — never derives one
 * from the URL: country slugs are per-locale data (decision 44), so a
 * URL-derived trail would print a slug where a country name belongs.
 * Renders nothing on a top-level page (a one-item trail is not a trail).
 */
export function Breadcrumbs({
  locale,
  trail,
}: {
  readonly locale: Locale;
  readonly trail: readonly BreadcrumbItem[];
}): React.ReactElement | null {
  if (trail.length < 2) {
    return null;
  }

  // Country.dc.html: `nav` 14 px `muted`, links in the accent-text link colour and underlined (the source's default
  // anchor style), " / " between, the current page a plain `span`. The source draws it as one inline run of text, so
  // it is built the same way (inline items, each link followed by its own " / "): the text sits exactly where the design
  // draws it, and each link is an inline link in a sentence (WCAG 2.2 SC 2.5.8 "Inline"). On top of that the tap area is
  // a separate 44 px high box centred on the text (`after:` pseudo-element, hit-tested as the link), at least 44 px wide,
  // from the text's left edge to the right; it covers the slash and its spaces, never the next link (maintainer
  // standing rule, 2026-12-04; the same technique as the footer links in docs/design/checklists/Shell.md A3).
  return (
    <nav aria-label={t(locale, "nav", "breadcrumbs.label")} className="text-[14px] text-muted">
      <ol className="m-0 list-none p-0">
        {trail.map((item, index) => {
          const isLast = index === trail.length - 1;
          return (
            <li key={`${item.label}-${String(index)}`} className="inline">
              {isLast || item.href === undefined ? (
                <span aria-current="page">{item.label}</span>
              ) : (
                <a
                  href={item.href}
                  className="relative text-accent-text underline after:absolute after:top-1/2 after:left-0 after:h-11 after:w-full after:min-w-11 after:-translate-y-1/2 after:content-['']"
                >
                  {item.label}
                </a>
              )}
              {!isLast && <span aria-hidden="true"> / </span>}
            </li>
          );
        })}
      </ol>
    </nav>
  );
}
