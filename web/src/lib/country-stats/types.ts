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

export interface CountryStats {
  readonly iso2: string;
  readonly names: LocalizedText;
  readonly slugs: LocalizedText;
  readonly updated: string;
  readonly eligible_jobs: number;
  readonly by_work_mode: { readonly remote?: number; readonly hybrid?: number; readonly onsite?: number };
  readonly by_role_family: Readonly<Record<string, number>>;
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
  readonly countries: readonly CountryStats[];
}
