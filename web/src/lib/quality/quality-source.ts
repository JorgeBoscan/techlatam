// Server-only: reads the committed quality numbers (`evals/<version>.json`, written by `make eval`) at build time, the
// same way `country-stats/countries-source.ts` reads its file. No client component may import this module, so no
// figure reaches a client bundle beyond the rendered HTML.
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";

export type MetricName = "accuracy" | "unknown_share" | "precision" | "recall" | "p_at_10" | "ndcg_at_10";

/** One metric across every release: `history` has one entry per release, oldest first, null where the file has none. */
export interface QualityRow {
  /** The raw key (a field, a region or a persona); the label falls back to it. */
  key: string;
  /** The translation key of its label in the `quality` namespace. */
  labelKey: string;
  metric: MetricName;
  current: number | null;
  previous: number | null;
  history: (number | null)[];
  /** `unknown_share` is the one metric where a rise is worse; used for display only. */
  higherIsWorse: boolean;
}

export interface QualityView {
  /** The newest release's version. */
  current: string;
  /** Every release, oldest first. */
  releases: string[];
  parser: QualityRow[];
  eligibility: QualityRow[];
  ranking: QualityRow[];
}

export interface EvalFile {
  /** The file name, for error messages. */
  name: string;
  data: unknown;
}

const VERSION_FILE = /^(\d+\.\d+\.\d+)\.json$/u;

type Json = Readonly<Record<string, unknown>>;

function isObject(value: unknown): value is Json {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function num(value: unknown): number | null {
  return typeof value === "number" && Number.isFinite(value) ? value : null;
}

function child(parent: unknown, key: string): unknown {
  // eslint-disable-next-line security/detect-object-injection -- key is a name from the newest evals file, read as data.
  return isObject(parent) ? parent[key] : undefined;
}

export function compareVersions(a: string, b: string): number {
  const pa = a.split(".").map(Number);
  const pb = b.split(".").map(Number);
  for (const [i, x] of pa.entries()) {
    // eslint-disable-next-line security/detect-object-injection -- i indexes the three semver parts.
    const diff = x - (pb[i] ?? 0);
    if (diff !== 0) return diff;
  }
  return 0;
}

/** The version files in a folder, parsed. A file that is not valid JSON fails with its name; other files are skipped. */
export function loadEvalFiles(dir: string): EvalFile[] {
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- dir is the repository's evals folder.
  return readdirSync(dir)
    .filter((name) => VERSION_FILE.test(name))
    .map((name) => {
      try {
        // eslint-disable-next-line security/detect-non-literal-fs-filename -- name comes from readdirSync above.
        return { name, data: JSON.parse(readFileSync(join(dir, name), "utf8")) as unknown };
      } catch (error) {
        throw new Error(`evals/${name} is not valid JSON: ${String(error)}`, { cause: error });
      }
    });
}

interface Spec {
  key: string;
  labelKey: string;
  metric: MetricName;
  /** Where the number sits in a release file. */
  read: (data: unknown) => number | null;
}

function field(group: "features" | "requirements", name: string, metric: MetricName): Spec {
  return {
    key: name,
    labelKey: `fields.${name}`,
    metric,
    read: (d) => num(child(child(child(d, group), name), metric)),
  };
}

function regionValue(data: unknown, name: string, metric: MetricName): number | null {
  const regions = child(data, "regions");
  const region = Array.isArray(regions) ? (regions as unknown[]).find((r) => child(r, "name") === name) : undefined;
  return num(child(region, metric));
}

/** What the page lists is whatever the newest release has; older releases only fill the history. */
function specs(newest: unknown): { parser: Spec[]; eligibility: Spec[]; ranking: Spec[] } {
  const parser = (["features", "requirements"] as const).flatMap((group) =>
    Object.keys(isObject(child(newest, group)) ? (child(newest, group) as Json) : {}).flatMap((name) => [
      field(group, name, "accuracy"),
      field(group, name, "unknown_share"),
    ]),
  );
  const regions = child(newest, "regions");
  const names = Array.isArray(regions)
    ? (regions as unknown[]).map((r) => child(r, "name")).filter((n) => typeof n === "string")
    : [];
  const eligibility: Spec[] = [
    { key: "country", labelKey: "fields.country", metric: "accuracy", read: (d) => num(child(d, "country_accuracy")) },
    ...names.flatMap((name) =>
      (["precision", "recall"] as const).map((metric) => ({
        key: name,
        labelKey: `regions.${name}`,
        metric,
        read: (d: unknown) => regionValue(d, name, metric),
      })),
    ),
  ];
  const ranking = Object.keys(isObject(child(newest, "ranking")) ? (child(newest, "ranking") as Json) : {}).flatMap(
    (persona) =>
      (["p_at_10", "ndcg_at_10"] as const).map((metric) => ({
        key: persona,
        labelKey: `personas.${persona}`,
        metric,
        read: (d: unknown) => num(child(child(child(d, "ranking"), persona), metric)),
      })),
  );
  return { parser, eligibility, ranking };
}

function row(spec: Spec, datas: readonly unknown[]): QualityRow {
  const history = datas.map((d) => spec.read(d));
  return {
    key: spec.key,
    labelKey: spec.labelKey,
    metric: spec.metric,
    current: history.at(-1) ?? null,
    previous: history.at(-2) ?? null,
    history,
    higherIsWorse: spec.metric === "unknown_share",
  };
}

/** The view model from parsed release files, in any order. Needs at least one. */
export function buildQuality(files: readonly EvalFile[]): QualityView {
  const versioned = files.map((f) => {
    const version = VERSION_FILE.exec(f.name)?.[1] ?? f.name.replace(/\.json$/u, "");
    if (!isObject(f.data)) throw new Error(`evals/${f.name} is not a JSON object`);
    return { version, data: f.data };
  });
  versioned.sort((a, b) => compareVersions(a.version, b.version));
  const newest = versioned.at(-1);
  if (newest === undefined) throw new Error("evals/ has no release file (run `make eval`)");
  const datas = versioned.map((v) => v.data);
  const all = specs(newest.data);
  return {
    current: newest.version,
    releases: versioned.map((v) => v.version),
    parser: all.parser.map((s) => row(s, datas)),
    eligibility: all.eligibility.map((s) => row(s, datas)),
    ranking: all.ranking.map((s) => row(s, datas)),
  };
}

let cached: QualityView | undefined;

/** The quality numbers of every committed release (`../evals` relative to `web/`, where `next build` and vitest run). */
export function quality(): QualityView {
  cached ??= buildQuality(loadEvalFiles(join(process.cwd(), "..", "evals")));
  return cached;
}
