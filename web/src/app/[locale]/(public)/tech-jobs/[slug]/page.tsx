// ARCHITECTURE §12.2's English route shape: /en/tech-jobs/{slug}. Thin
// wrapper around web/src/app/[locale]/(public)/country/route-helpers.tsx
// — see that file's header comment for why each locale needs its own
// literal-segment folder under static export.
import { metadataForLocale, renderCountryPage, staticParamsForLocale } from "../../country/route-helpers";

export const dynamicParams = false;

export function generateStaticParams(): { locale: "en"; slug: string }[] {
  return staticParamsForLocale("en");
}

export const generateMetadata = metadataForLocale("en");

export default renderCountryPage;
