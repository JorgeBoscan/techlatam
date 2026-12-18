import enAccount from "@/locales/en/account.json";
import enAddJob from "@/locales/en/add-job.json";
import enAdmin from "@/locales/en/admin.json";
import enAiRun from "@/locales/en/ai-run.json";
import enApplications from "@/locales/en/applications.json";
import enCommon from "@/locales/en/common.json";
import enConnect from "@/locales/en/connect.json";
import enContent from "@/locales/en/content.json";
import enCountries from "@/locales/en/countries.json";
import enCoverage from "@/locales/en/coverage.json";
import enHero from "@/locales/en/hero.json";
import enJob from "@/locales/en/job.json";
import enLanding from "@/locales/en/landing.json";
import enNav from "@/locales/en/nav.json";
import enOauth from "@/locales/en/oauth.json";
import enOnboarding from "@/locales/en/onboarding.json";
import enPause from "@/locales/en/pause.json";
import enPrivacy from "@/locales/en/privacy.json";
import enQuality from "@/locales/en/quality.json";
import enSettings from "@/locales/en/settings.json";
import enTailor from "@/locales/en/tailor.json";
import enTailorConsent from "@/locales/en/tailor-consent.json";
import enToday from "@/locales/en/today.json";
import enUi from "@/locales/en/ui.json";
import esAccount from "@/locales/es/account.json";
import esAddJob from "@/locales/es/add-job.json";
import esAdmin from "@/locales/es/admin.json";
import esAiRun from "@/locales/es/ai-run.json";
import esApplications from "@/locales/es/applications.json";
import esCommon from "@/locales/es/common.json";
import esConnect from "@/locales/es/connect.json";
import esContent from "@/locales/es/content.json";
import esCountries from "@/locales/es/countries.json";
import esCoverage from "@/locales/es/coverage.json";
import esHero from "@/locales/es/hero.json";
import esJob from "@/locales/es/job.json";
import esLanding from "@/locales/es/landing.json";
import esNav from "@/locales/es/nav.json";
import esOauth from "@/locales/es/oauth.json";
import esOnboarding from "@/locales/es/onboarding.json";
import esPause from "@/locales/es/pause.json";
import esPrivacy from "@/locales/es/privacy.json";
import esQuality from "@/locales/es/quality.json";
import esSettings from "@/locales/es/settings.json";
import esTailor from "@/locales/es/tailor.json";
import esTailorConsent from "@/locales/es/tailor-consent.json";
import esToday from "@/locales/es/today.json";
import esUi from "@/locales/es/ui.json";
import ptAccount from "@/locales/pt/account.json";
import ptAddJob from "@/locales/pt/add-job.json";
import ptAdmin from "@/locales/pt/admin.json";
import ptAiRun from "@/locales/pt/ai-run.json";
import ptApplications from "@/locales/pt/applications.json";
import ptCommon from "@/locales/pt/common.json";
import ptConnect from "@/locales/pt/connect.json";
import ptContent from "@/locales/pt/content.json";
import ptCountries from "@/locales/pt/countries.json";
import ptCoverage from "@/locales/pt/coverage.json";
import ptHero from "@/locales/pt/hero.json";
import ptJob from "@/locales/pt/job.json";
import ptLanding from "@/locales/pt/landing.json";
import ptNav from "@/locales/pt/nav.json";
import ptOauth from "@/locales/pt/oauth.json";
import ptOnboarding from "@/locales/pt/onboarding.json";
import ptPause from "@/locales/pt/pause.json";
import ptPrivacy from "@/locales/pt/privacy.json";
import ptQuality from "@/locales/pt/quality.json";
import ptSettings from "@/locales/pt/settings.json";
import ptTailor from "@/locales/pt/tailor.json";
import ptTailorConsent from "@/locales/pt/tailor-consent.json";
import ptToday from "@/locales/pt/today.json";
import ptUi from "@/locales/pt/ui.json";

import { formatNumber } from "./format";
import { type Locale, localeToBcp47 } from "./locales";
import type { Namespace } from "./namespaces";

// Namespace -> locale -> JSON module. Add a new namespace's three
// imports above and one entry per locale here (see namespaces.ts).
//
// "nav" and "landing" (WP07) are added here rather than left for a
// later WP to wire: namespaces.ts and dictionaries.ts are WP04's files,
// not WP07's owned_files, but a namespace with no dictionaries.ts entry
// can't be read through t() at all — the same "out-of-map edit, same
// pattern as WP04's --shadow-menu addition to globals.css" situation;
// recorded in docs/DECISIONS.md and this WP's handover note.
// "account" (WP12) follows the same out-of-map pattern. "today" (WP14)
// follows it too — namespaces.ts/dictionaries.ts aren't in WP14's
// owned_files either, same situation, recorded in docs/DECISIONS.md.
// "job" (WP15) follows it too, for the same reason. "applications" (WP23)
// follows it too.
const dictionaries = {
  en: {
    common: enCommon,
    nav: enNav,
    landing: enLanding,
    account: enAccount,
    "add-job": enAddJob,
    admin: enAdmin,
    "ai-run": enAiRun,
    applications: enApplications,
    connect: enConnect,
    content: enContent,
    coverage: enCoverage,
    countries: enCountries,
    hero: enHero,
    job: enJob,
    oauth: enOauth,
    onboarding: enOnboarding,
    pause: enPause,
    privacy: enPrivacy,
    quality: enQuality,
    settings: enSettings,
    tailor: enTailor,
    "tailor-consent": enTailorConsent,
    today: enToday,
    ui: enUi,
  },
  es: {
    common: esCommon,
    nav: esNav,
    landing: esLanding,
    account: esAccount,
    "add-job": esAddJob,
    admin: esAdmin,
    "ai-run": esAiRun,
    applications: esApplications,
    connect: esConnect,
    content: esContent,
    coverage: esCoverage,
    countries: esCountries,
    hero: esHero,
    job: esJob,
    oauth: esOauth,
    onboarding: esOnboarding,
    pause: esPause,
    privacy: esPrivacy,
    quality: esQuality,
    settings: esSettings,
    tailor: esTailor,
    "tailor-consent": esTailorConsent,
    today: esToday,
    ui: esUi,
  },
  pt: {
    common: ptCommon,
    nav: ptNav,
    landing: ptLanding,
    account: ptAccount,
    "add-job": ptAddJob,
    admin: ptAdmin,
    "ai-run": ptAiRun,
    applications: ptApplications,
    connect: ptConnect,
    content: ptContent,
    coverage: ptCoverage,
    countries: ptCountries,
    hero: ptHero,
    job: ptJob,
    oauth: ptOauth,
    onboarding: ptOnboarding,
    pause: ptPause,
    privacy: ptPrivacy,
    quality: ptQuality,
    settings: ptSettings,
    tailor: ptTailor,
    "tailor-consent": ptTailorConsent,
    today: ptToday,
    ui: ptUi,
  },
} satisfies Record<Locale, Record<Namespace, unknown>>;

type Dictionaries = typeof dictionaries;

// English is the schema every other locale is checked against
// (check:locales enforces identical key sets at build time), so the key
// type is derived only from English. A typo in a call site's key is a
// TypeScript error here, not a runtime `undefined` — see
// src/i18n/dictionaries.test.ts for the deliberate-typo proof.
type EnglishDictionary<NS extends Namespace> = Dictionaries["en"][NS];

/** Every dotted path to a string leaf in T, e.g. "themeMenu.light". */
type MessageKey<NS extends Namespace, T = EnglishDictionary<NS>> = T extends string
  ? never
  : {
      [K in keyof T & string]: T[K] extends string ? K : `${K}.${MessageKey<NS, T[K]>}`;
    }[keyof T & string];

function lookup(dict: unknown, path: string): unknown {
  return path.split(".").reduce<unknown>((acc, part) => {
    if (typeof acc !== "object" || acc === null || !(part in acc)) {
      return undefined;
    }
    // eslint-disable-next-line security/detect-object-injection -- `part` is one dot-split segment of a key whose literal union type is derived from the English dictionary at the call site (MessageKey<NS>), never external input.
    return (acc as Record<string, unknown>)[part];
  }, dict);
}

/** Replaces `{name}`-style placeholders. Substitution only — no plural categories (research.md R2). */
function interpolate(template: string, params?: Readonly<Record<string, string | number>>): string {
  if (params === undefined) {
    return template;
  }
  return template.replace(/\{(\w+)\}/g, (match, name: string) =>
    // eslint-disable-next-line security/detect-object-injection -- `name in params` just above guards this read; params is a caller-supplied, bounded interpolation map, never external input.
    name in params ? String(params[name]) : match,
  );
}

/**
 * Looks up `namespace.key` for `locale` and interpolates `{name}`
 * placeholders. The key type comes from the English dictionary, so a
 * typo fails `tsc --noEmit`. The runtime guard below should be
 * unreachable: T016 404s any locale outside SUPPORTED_LOCALES, and
 * check:locales fails the build on any key missing from any locale — if
 * it ever fires, one of those invariants broke.
 */
export function t<NS extends Namespace>(
  locale: Locale,
  namespace: NS,
  key: MessageKey<NS>,
  params?: Readonly<Record<string, string | number>>,
): string {
  // eslint-disable-next-line security/detect-object-injection -- locale: Locale and namespace: NS are both closed literal-union types, not external input.
  const raw = lookup(dictionaries[locale][namespace], key);
  if (typeof raw !== "string") {
    throw new Error(`i18n: "${key}" missing from ${locale}/${namespace} (check:locales should have caught this)`);
  }
  return interpolate(raw, params);
}

/** The base of every `base.other` key: a message that has plural forms (`base.one`, `base.other`). */
export type PluralKey<NS extends Namespace> =
  MessageKey<NS> extends infer K ? (K extends `${infer Base}.other` ? Base : never) : never;

/**
 * A message with plural forms: picks `base.<category>` for `count` by the locale's Intl.PluralRules, falling
 * back to `base.other`, and fills `{count}` with the formatted number. Only the categories a locale's
 * dictionary defines are used (en, es and pt need `one` and `other`).
 */
export function tPlural<NS extends Namespace>(
  locale: Locale,
  namespace: NS,
  base: PluralKey<NS>,
  count: number,
): string {
  const key: string = base;
  const category = new Intl.PluralRules(localeToBcp47(locale)).select(count);
  const formatted = formatNumber(locale, count);
  // eslint-disable-next-line security/detect-object-injection -- locale: Locale and namespace: NS are closed literal-union types, not external input.
  const dict = dictionaries[locale][namespace];
  const raw = lookup(dict, `${key}.${category}`) ?? lookup(dict, `${key}.other`);
  if (typeof raw !== "string") {
    throw new Error(`i18n: "${key}.other" missing from ${locale}/${namespace}`);
  }
  return interpolate(raw, { count: formatted });
}

/**
 * Like `t`, but for a key that is data rather than a literal from the
 * dictionary's type (e.g. a taxonomy key): no typed-key constraint, and
 * a missing key returns `undefined` so the caller can fall back instead
 * of the build failing. Use `t` whenever the key is known at compile time.
 */
export function tOptional(
  locale: Locale,
  namespace: Namespace,
  key: string,
  params?: Readonly<Record<string, string | number>>,
): string | undefined {
  // eslint-disable-next-line security/detect-object-injection -- locale: Locale and namespace: Namespace are both closed literal-union types, not external input.
  const raw = lookup(dictionaries[locale][namespace], key);
  return typeof raw === "string" ? interpolate(raw, params) : undefined;
}

/**
 * A whole namespace, typed from English (every locale has the same keys).
 * For a client component that gets its copy as props: it can't call `t`
 * without bundling every dictionary.
 */
export function messages<NS extends Namespace>(locale: Locale, namespace: NS): EnglishDictionary<NS> {
  // eslint-disable-next-line security/detect-object-injection -- locale: Locale and namespace: NS are both closed literal-union types, not external input.
  return dictionaries[locale][namespace];
}
