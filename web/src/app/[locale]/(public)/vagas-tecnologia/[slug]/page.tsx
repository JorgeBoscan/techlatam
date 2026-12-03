// ARCHITECTURE §12.2's Portuguese route shape: /pt/vagas-tecnologia/{pais}.
// See web/src/app/[locale]/(public)/country/route-helpers.tsx's header
// comment for why each locale needs its own literal-segment folder.
import { metadataForLocale, renderCountryPage, staticParamsForLocale } from "../../country/route-helpers";

export const dynamicParams = false;

export function generateStaticParams(): { locale: "pt"; slug: string }[] {
  return staticParamsForLocale("pt");
}

export const generateMetadata = metadataForLocale("pt");

export default renderCountryPage;
