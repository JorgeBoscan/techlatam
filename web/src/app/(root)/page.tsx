import type { Metadata } from "next";

import { t } from "@/i18n/dictionaries";
import { localePath } from "@/i18n/locales";
import { buildAlternates } from "@/lib/seo/alternates";
import { absoluteUrl } from "@/lib/seo/site";

import { RootRedirect } from "./root-redirect";

/**
 * What a search engine or a link preview reads at `/` (v0-40): the en landing's title, description and Open Graph /
 * Twitter tags, from the same en translations the `[locale]` landing uses, so no copy of its own. Plus `<link
 * rel="alternate" hreflang>` for each language and `x-default` (ARCHITECTURE §12.1): the root is the language-neutral
 * entry, so x-default is `/` itself, not `/en`; the three languages are the ones every other page names
 * (`buildAlternates`).
 */
export function generateMetadata(): Metadata {
  const { languages } = buildAlternates("en", {
    en: localePath("en"),
    es: localePath("es"),
    pt: localePath("pt"),
  });
  const title = t("en", "landing", "meta.title");
  const description = t("en", "landing", "meta.description");
  return {
    title,
    description,
    alternates: { canonical: absoluteUrl("/"), languages: { ...languages, "x-default": absoluteUrl("/") } },
    openGraph: { title, description },
    twitter: { card: "summary_large_image", title, description },
  };
}

export default function RootRedirectPage(): React.ReactElement {
  return <RootRedirect />;
}
