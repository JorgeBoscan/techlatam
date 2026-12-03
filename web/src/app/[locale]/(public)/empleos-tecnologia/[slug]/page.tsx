// ARCHITECTURE §12.2's Spanish route shape: /es/empleos-tecnologia/{pais}.
// See web/src/app/[locale]/(public)/country/route-helpers.tsx's header
// comment for why each locale needs its own literal-segment folder.
import { metadataForLocale, renderCountryPage, staticParamsForLocale } from "../../country/route-helpers";

export const dynamicParams = false;

export function generateStaticParams(): { locale: "es"; slug: string }[] {
  return staticParamsForLocale("es");
}

export const generateMetadata = metadataForLocale("es");

export default renderCountryPage;
