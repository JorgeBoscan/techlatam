import { Breadcrumbs } from "@/components/public/breadcrumbs";
import { t } from "@/i18n/dictionaries";
import { type Locale, localePath } from "@/i18n/locales";
import { generatedDate } from "@/lib/country-stats";
import { countriesFile } from "@/lib/country-stats/countries-source";
import type { Coverage } from "@/lib/country-stats/coverage";
import { coverageCountriesView, coverageView } from "@/lib/country-stats/live-views";

import { PageMain } from "../content-page";
import { CountryPageCta } from "../country/cta";
import { LiveCoverage } from "./live-coverage";

function Cta({ locale }: { readonly locale: Locale }): React.ReactElement {
  return (
    <div className="flex flex-wrap items-start gap-4">
      <CountryPageCta locale={locale} />
    </div>
  );
}

/**
 * The Coverage page (PRD F9), built at export time: data, or empty (no boards and no companies: a message and the call to
 * action, no stats, no lists). The breadcrumbs and the call to action are built here; everything between them is
 * `LiveCoverage`, which keeps the built numbers and follows newer live answers (live-coverage.tsx).
 */
export function CoveragePageContent({
  locale,
  data,
}: {
  readonly locale: Locale;
  readonly data: Coverage;
}): React.ReactElement {
  const file = countriesFile();
  return (
    <PageMain>
      <Breadcrumbs
        locale={locale}
        trail={[
          { label: t(locale, "nav", "breadcrumbs.root"), href: localePath(locale) },
          { label: t(locale, "coverage", "breadcrumb") },
        ]}
      />
      <LiveCoverage
        locale={locale}
        build={coverageView(data)}
        buildCountries={coverageCountriesView(file, locale)}
        countriesGenerated={generatedDate()}
      />
      <Cta locale={locale} />
    </PageMain>
  );
}
