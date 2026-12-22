import type { Locale } from "@/i18n/locales";

/**
 * A job type's label inside a sentence ("Remote design jobs", "Vagas de design"): words are lower-cased unless they
 * are acronyms or carry their own capitals (QA, IT, HR, DevOps, SRE), so "People and HR" reads "people and HR" and
 * "DevOps / SRE" stays as written. Uses the page's locale for the case mapping.
 */
export function typeInSentence(locale: Locale, label: string): string {
  return label
    .split(" ")
    .map((word) => (/\p{Lu}/u.test(word.slice(1)) ? word : word.toLocaleLowerCase(locale)))
    .join(" ");
}
