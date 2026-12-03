// T057: the three free JSON-LD types ARCHITECTURE §12.1 asks for
// (`Organization`, `WebSite`, `WebApplication`) and nothing else — most
// of all, never `JobPosting` (the service has no public job pages;
// `scripts/check-structured-data.ts` proves its absence mechanically
// across the whole build output, not just by review here).
import { siteOrigin } from "@/lib/seo/site";

const SCHEMA_ORG = "https://schema.org";

export interface JsonLdObject {
  readonly "@context": typeof SCHEMA_ORG;
  readonly "@type": string;
  readonly [key: string]: unknown;
}

/** The organisation itself, independent of any one page's locale. No `logo`: the brand has no icon yet (web/AGENTS.md — "favicon and app icons are still to be designed"), and a JSON-LD logo URL pointing at nothing is worse than an absent field. */
export function organizationJsonLd(): JsonLdObject {
  return {
    "@context": SCHEMA_ORG,
    "@type": "Organization",
    name: "TechLatam",
    url: siteOrigin(),
  };
}

/** `WebSite`, scoped to the one locale rendering it — each locale's root is its own URL (the three localized trees are alternates of each other, not copies, see T054). */
export function webSiteJsonLd(path: string): JsonLdObject {
  return {
    "@context": SCHEMA_ORG,
    "@type": "WebSite",
    name: "TechLatam",
    url: `${siteOrigin()}${path}`,
  };
}

/**
 * `WebApplication` (T057 step 1): the landing page and "Connect your
 * AI" are its natural homes — the landing page is the application's
 * front door, and "Connect your AI" is where a visitor sets it up as a
 * tool. `offers.price: "0"` reflects PRD §4/§11: no payments anywhere
 * in the service, a fact safe to assert in structured data because it
 * is permanently true, not a promotional claim.
 */
export function webApplicationJsonLd(path: string): JsonLdObject {
  return {
    "@context": SCHEMA_ORG,
    "@type": "WebApplication",
    name: "TechLatam",
    url: `${siteOrigin()}${path}`,
    applicationCategory: "BusinessApplication",
    operatingSystem: "Any",
    offers: { "@type": "Offer", price: "0", priceCurrency: "USD" },
  };
}
