import { t, tOptional } from "@/i18n/dictionaries";
import { type Locale, localeToBcp47 } from "@/i18n/locales";
import type { components } from "@/types/api";

type KitItem = components["schemas"]["KitItem"];

const ELIGIBILITY_KEYS = {
  eligible: "detail.applyKitOpen",
  restricted: "detail.applyKitRestricted",
  contractor: "detail.applyKitContractor",
} as const;

function languageLine(locale: Locale, code: string, level: string | undefined): string | undefined {
  const name = new Intl.DisplayNames([localeToBcp47(locale)], { type: "language", fallback: "none" }).of(code);
  if (!name) return undefined;
  const shown = name.charAt(0).toLocaleUpperCase(localeToBcp47(locale)) + name.slice(1);
  if (!level) return shown;
  return `${shown} ${level === "native" ? t(locale, "job", "detail.applyKitLevelNative") : level}`;
}

/**
 * The kit line in the page's language. The API's `label` is English (MCP's text); `value` and `level` are its canonical
 * vocabulary, so the page can translate. A line without them (an older server, a skill) or with a value this page does
 * not know shows the label.
 */
export function kitLabel(locale: Locale, item: KitItem): string {
  const { value, level } = item;
  if (!value) return item.label;
  if (item.kind === "seniority") {
    const name = tOptional(locale, "onboarding", `seniorityOptions.${value}`);
    return name ? t(locale, "job", "detail.applyKitSeniority", { level: name }) : item.label;
  }
  if (item.kind === "language") return languageLine(locale, value, level) ?? item.label;
  if (item.kind === "eligibility" && value in ELIGIBILITY_KEYS) {
    return t(locale, "job", ELIGIBILITY_KEYS[value as keyof typeof ELIGIBILITY_KEYS]);
  }
  return item.label;
}
