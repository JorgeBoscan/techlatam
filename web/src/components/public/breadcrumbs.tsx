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

  return (
    <nav aria-label={t(locale, "nav", "breadcrumbs.label")} className="mx-auto max-w-[1200px] px-5 py-3 sm:px-6">
      <ol className="flex flex-wrap items-center gap-x-2 gap-y-1 text-sm text-muted">
        {trail.map((item, index) => {
          const isLast = index === trail.length - 1;
          return (
            <li key={`${item.label}-${String(index)}`} className="flex items-center gap-2">
              {index > 0 && (
                <span aria-hidden="true" className="text-border">
                  /
                </span>
              )}
              {isLast || item.href === undefined ? (
                <span aria-current="page" className="font-medium text-text">
                  {item.label}
                </span>
              ) : (
                // min-h-11 min-w-11: WP23's tail sweep measured this at
                // 17-20px tall (below NFR-003's 44px floor) — every
                // breadcrumb trail on a public page goes through this
                // one link.
                <a
                  href={item.href}
                  className="inline-flex min-h-11 min-w-11 items-center hover:text-text hover:underline"
                >
                  {item.label}
                </a>
              )}
            </li>
          );
        })}
      </ol>
    </nav>
  );
}
