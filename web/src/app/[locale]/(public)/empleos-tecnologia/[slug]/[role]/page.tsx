// Country by job type page, /es/empleos-tecnologia/{country}/{type}: a thin wrapper around country-role/route-helpers.tsx (see
// country/route-helpers.tsx for why each locale needs its own literal-segment folder under static export).
import { metadataForLocale, renderCountryRolePage, staticParamsForLocale } from "../../../country-role/route-helpers";

export const dynamicParams = false;

export function generateStaticParams(): { locale: "es"; slug: string; role: string }[] {
  return staticParamsForLocale("es");
}

export const generateMetadata = metadataForLocale("es");

export default renderCountryRolePage;
