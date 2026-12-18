// The list of translation namespaces. Each namespace is three files,
// one per locale, at `src/locales/{en,es,pt}/<namespace>.json`.
//
// To add a namespace (one per later work package, so WPs never collide
// on one shared JSON file):
//   1. Create the three files: `src/locales/en/<name>.json`,
//      `src/locales/es/<name>.json`, `src/locales/pt/<name>.json`.
//   2. Add "<name>" to NAMESPACES below.
//   3. Add the matching entry to each locale's branch in
//      `src/i18n/dictionaries.ts`.
// `check:locales` then covers it automatically — it reads the directory
// tree, not this list.
export const NAMESPACES = [
  "common",
  "nav",
  "landing",
  "account",
  "add-job",
  "admin",
  "ai-run",
  "applications",
  "connect",
  "content",
  "coverage",
  "countries",
  "hero",
  "job",
  "oauth",
  "onboarding",
  "pause",
  "privacy",
  "quality",
  "settings",
  "tailor",
  "tailor-consent",
  "today",
  "ui",
] as const;

export type Namespace = (typeof NAMESPACES)[number];
