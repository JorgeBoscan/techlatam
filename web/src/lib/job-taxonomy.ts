// The job facet taxonomies the Today list filters on.
//
// These live outside `api-mock/**` on purpose: the filter UI needs them in
// every build, while `api-mock/fixtures/jobs.ts` — which holds the fixture
// job records, including a deliberate `<script>` title — must not ship at
// all (C-011). While they sat in that file, importing a taxonomy constant
// dragged the whole fixture set into the production bundle.
//
// Deliberately small taxonomies so every value is guaranteed at least one
// fixture job (and the mock's exclusion rule guarantees at least one
// combination returns none).
export const WORK_MODES = ["remote", "hybrid", "on_site"] as const;
export const ROLE_FAMILIES = ["engineering", "design", "data", "product", "devops_sre"] as const;
export const SENIORITIES = ["junior", "mid", "senior", "staff"] as const;
export const EMPLOYMENT_TYPES = ["employee", "contractor"] as const;
export const LANGUAGES = ["en", "es", "pt"] as const;

export type WorkMode = (typeof WORK_MODES)[number];
export type RoleFamily = (typeof ROLE_FAMILIES)[number];
export type Seniority = (typeof SENIORITIES)[number];
export type EmploymentType = (typeof EMPLOYMENT_TYPES)[number];
export type Language = (typeof LANGUAGES)[number];
