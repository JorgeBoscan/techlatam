import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { localePath } from "@/i18n/locales";

/** Home / Countries / {Country} — nav.breadcrumbs is WP04's existing namespace, reused rather than duplicated. */
export function CountryBreadcrumbs({
  locale,
  countryName,
}: {
  readonly locale: Locale;
  readonly countryName: string;
}): React.ReactElement {
  return (
    <nav aria-label={t(locale, "nav", "breadcrumbs.label")} className="text-sm text-muted">
      <ol className="flex flex-wrap items-center gap-2">
        {/* inline-flex min-h-11 min-w-11 items-center on both links below:
            WP23's tail sweep measured these at ~15-23px tall (below
            NFR-003's 44px floor) — the same finding and fix as
            `components/public/breadcrumbs.tsx`'s link, a near-duplicate
            of this component (reported separately, not consolidated
            here under this WP's scope). */}
        <li>
          <a href={localePath(locale)} className="inline-flex min-h-11 min-w-11 items-center hover:text-text">
            {t(locale, "nav", "breadcrumbs.root")}
          </a>
        </li>
        <li aria-hidden="true">/</li>
        <li>
          <a
            href={`${localePath(locale)}/countries`}
            className="inline-flex min-h-11 min-w-11 items-center hover:text-text"
          >
            {t(locale, "nav", "header.countries")}
          </a>
        </li>
        <li aria-hidden="true">/</li>
        <li aria-current="page" className="text-text">
          {countryName}
        </li>
      </ol>
    </nav>
  );
}
