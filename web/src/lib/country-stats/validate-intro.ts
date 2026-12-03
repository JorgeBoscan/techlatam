// Split out of validate.ts (see that file's header comment): this is
// the one check in T043 that touches the filesystem, so it is imported
// only by `(public)/country/route-helpers.tsx` (a server-only module,
// run once per build at module scope) — never by index.ts, which is
// reachable from a client component (locale-menu.tsx) and cannot carry
// a `node:fs` import without breaking the Turbopack client bundle.
// Review cycle 1, finding 8: this comment used to name a
// `scripts/validate-countries-fixture.ts` that was never written; fixed
// to match the real importer, which is also what index.ts's own
// comment already says.
import { existsSync, readFileSync } from "node:fs";
import { join } from "node:path";

import type { CountryStats } from "./types";
import type { Violation } from "./validate";

/**
 * data-model.md's CountryIntro: a published country must have a
 * non-empty `{iso2}.{lang}.md` for all three locales under contentDir
 * (`web/content/countries/`, WP10's owned_files). Decided here rather
 * than in WP10 so publication stays a data question with one owner
 * (T043 step 6) — an unpublished country's missing intro is not an
 * error, since F19 never shows one.
 */
export function validatePublishedIntros(
  countries: readonly CountryStats[],
  published: (c: CountryStats) => boolean,
  contentDir: string,
): Violation[] {
  const violations: Violation[] = [];
  for (const country of countries) {
    if (!published(country)) {
      continue;
    }
    for (const lang of ["en", "es", "pt"] as const) {
      const path = join(contentDir, `${country.iso2}.${lang}.md`);
      // eslint-disable-next-line security/detect-non-literal-fs-filename -- country.iso2 is validated (ISO2_RE) fixture data, never external input; contentDir is fixed at the call site.
      if (!existsSync(path)) {
        violations.push({
          country: country.iso2,
          field: `content/countries/${country.iso2}.${lang}.md`,
          message: "is required for a published country and is missing",
        });
        continue;
      }
      // eslint-disable-next-line security/detect-non-literal-fs-filename -- same path, already shown to exist above.
      if (readFileSync(path, "utf8").trim().length === 0) {
        violations.push({
          country: country.iso2,
          field: `content/countries/${country.iso2}.${lang}.md`,
          message: "exists but is empty",
        });
      }
    }
  }
  return violations;
}
