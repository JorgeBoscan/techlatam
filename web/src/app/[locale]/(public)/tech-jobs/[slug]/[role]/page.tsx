// Country by job type page, /en/tech-jobs/{country}/{type}: a thin wrapper around country-role/route-helpers.tsx (see
// country/route-helpers.tsx for why each locale needs its own literal-segment folder under static export).
import { metadataForLocale, renderCountryRolePage, staticParamsForLocale } from "../../../country-role/route-helpers";

export const dynamicParams = false;

export function generateStaticParams(): { locale: "en"; slug: string; role: string }[] {
  return staticParamsForLocale("en");
}

export const generateMetadata = metadataForLocale("en");

export default renderCountryRolePage;
