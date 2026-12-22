// Country by job type page, /pt/vagas-tecnologia/{country}/{type}: a thin wrapper around country-role/route-helpers.tsx (see
// country/route-helpers.tsx for why each locale needs its own literal-segment folder under static export).
import { metadataForLocale, renderCountryRolePage, staticParamsForLocale } from "../../../country-role/route-helpers";

export const dynamicParams = false;

export function generateStaticParams(): { locale: "pt"; slug: string; role: string }[] {
  return staticParamsForLocale("pt");
}

export const generateMetadata = metadataForLocale("pt");

export default renderCountryRolePage;
