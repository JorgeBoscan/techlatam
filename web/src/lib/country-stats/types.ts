// Shapes mirroring web/schemas/countries.v1.json (byte-identical to
// kitty-specs/trilingual-website-01M8P6HG/contracts/countries.schema.json
// — the planning copy is what the backend mission implementing `cmd/stats`
// will be handed; keep the two in lockstep). No type here may describe a
// job: no title, no description, no job URL (data-model.md invariant 1).

export interface LocalizedText {
  readonly en: string;
  readonly es: string;
  readonly pt: string;
}

export interface TopCompany {
  readonly name: string;
  readonly count: number;
}

export interface SalaryRanges {
  readonly currency: string;
  readonly p25: number;
  readonly p50: number;
  readonly p75: number;
}

export interface RoleFamily {
  readonly key: string;
  readonly labels: LocalizedText;
  readonly slugs: LocalizedText;
}

export interface SeniorityBand {
  readonly key: string;
  readonly labels: LocalizedText;
}

export interface Percentiles {
  readonly p25: number;
  readonly p50: number;
  readonly p75: number;
}

export interface BandRange extends Percentiles {
  readonly jobs: number;
}

/** One job type's figures in one country; the salary ranges are US$ only (no conversion). */
export interface RoleStats {
  readonly eligible_jobs: number;
  readonly by_work_mode: { readonly remote?: number; readonly hybrid?: number; readonly onsite?: number };
  readonly top_companies: readonly TopCompany[];
  readonly salaried_jobs: number;
  readonly english_required_share: number;
  readonly employment_split: { readonly employee: number; readonly contractor: number };
  readonly usd_salaried_jobs: number;
  readonly usd_salary_range?: Percentiles;
  readonly usd_salary_bands?: Readonly<Record<string, BandRange>>;
}

export interface CountryStats {
  readonly iso2: string;
  readonly names: LocalizedText;
  readonly slugs: LocalizedText;
  readonly updated: string;
  readonly eligible_jobs: number;
  readonly by_work_mode: { readonly remote?: number; readonly hybrid?: number; readonly onsite?: number };
  readonly by_role_family: Readonly<Record<string, number>>;
  readonly roles: Readonly<Record<string, RoleStats>>;
  readonly top_companies: readonly TopCompany[];
  readonly salaried_jobs: number;
  readonly salary_ranges?: SalaryRanges;
  readonly english_required_share: number;
  readonly employment_split: { readonly employee: number; readonly contractor: number };
}

export interface CountriesConfig {
  readonly min_jobs: number;
  readonly min_salaried_jobs: number;
}

export interface CountriesFile {
  readonly version: 1;
  readonly generated: string;
  readonly config?: CountriesConfig;
  readonly role_families: readonly RoleFamily[];
  readonly seniority_bands: readonly SeniorityBand[];
  readonly countries: readonly CountryStats[];
}

/** A countries file that passed `validateConfig`: its publication thresholds are present. */
export type ValidCountriesFile = CountriesFile & { readonly config: CountriesConfig };
