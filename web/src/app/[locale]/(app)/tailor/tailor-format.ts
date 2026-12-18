import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import type { CVContent, CvLabels } from "@/lib/cv-file/layout";

/** "4 years", "7 months": Intl names the unit in the page's language, so there is no plural table to keep. */
export function formatDuration(locale: Locale, months: number): string {
  const [unit, amount] = months >= 12 ? (["year", Math.round(months / 12)] as const) : (["month", months] as const);
  return new Intl.NumberFormat(locale, { style: "unit", unit, unitDisplay: "long" }).format(amount);
}

/** The words the downloaded file uses, in the page's language. */
export function fileLabels(locale: Locale): CvLabels {
  return {
    summary: t(locale, "tailor", "file.summary"),
    experience: t(locale, "tailor", "file.experience"),
    education: t(locale, "tailor", "file.education"),
    certifications: t(locale, "tailor", "file.certifications"),
    duration: (months) => formatDuration(locale, months),
  };
}

/** `cv-{company}-{title}.docx`: ASCII, lowercase, hyphens, and short enough for any file system. */
export function fileName(extension: "docx" | "pdf", company: string, title: string): string {
  const slug = `cv-${company}-${title}`
    .normalize("NFKD")
    .replace(/\p{M}/gu, "")
    .toLowerCase()
    .replaceAll(/[^a-z0-9]/g, "-")
    .split("-")
    .filter(Boolean)
    .join("-")
    .slice(0, 80)
    .replace(/-$/, "");
  return `${slug}.${extension}`;
}

/** The marker the tailoring puts on a statement the CV does not back up. */
export const CONFIRM_MARK = "[confirm]";

type Role = NonNullable<CVContent["roles"]>[number];

/** A role's structural facts, which the tailoring copies unchanged: they say which original role a tailored one is. */
const roleKey = (r: Role): string => `${r.title ?? ""}|${r.company ?? ""}|${String(r.start_year ?? "")}`;

/**
 * The tailored bullets to highlight, as `roles[i].bullets[j]` paths of the tailored content: those whose text is not,
 * word for word, one of the bullets of the original role they belong to. Comparing text (not positions) keeps a
 * reordered or shortened list right; a role with no original counterpart is all changed.
 */
export function changedPaths(original: CVContent, tailored: CVContent): ReadonlySet<string> {
  const before = new Map<string, Set<string>>();
  for (const role of original.roles ?? []) {
    const bullets = before.get(roleKey(role)) ?? new Set<string>();
    for (const b of role.bullets ?? []) bullets.add(b);
    before.set(roleKey(role), bullets);
  }
  const out = new Set<string>();
  (tailored.roles ?? []).forEach((role, i) => {
    const known = before.get(roleKey(role));
    (role.bullets ?? []).forEach((bullet, j) => {
      if (!known?.has(bullet)) out.add(`roles[${String(i)}].bullets[${String(j)}]`);
    });
  });
  return out;
}

export function isHighlighted(paths: ReadonlySet<string>, role: number, bullet: number, text: string): boolean {
  return text.includes(CONFIRM_MARK) || paths.has(`roles[${String(role)}].bullets[${String(bullet)}]`);
}
