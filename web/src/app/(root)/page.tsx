import type { Metadata } from "next";

import { localePath } from "@/i18n/locales";
import { buildAlternates } from "@/lib/seo/alternates";
import { absoluteUrl } from "@/lib/seo/site";

import { RootRedirect } from "./root-redirect";

/**
 * `<link rel="alternate" hreflang>` for each language plus `x-default` (ARCHITECTURE §12.1). The root is the
 * language-neutral entry, so x-default is `/` itself, not `/en`; the three languages are the ones every other page
 * names (`buildAlternates`).
 */
export function generateMetadata(): Metadata {
  const { languages } = buildAlternates("en", {
    en: localePath("en"),
    es: localePath("es"),
    pt: localePath("pt"),
  });
  return { alternates: { languages: { ...languages, "x-default": absoluteUrl("/") } } };
}

export default function RootRedirectPage(): React.ReactElement {
  return <RootRedirect />;
}
