import { findUser, requireAdmin, validReason } from "@/lib/api-mock/admin";
import type { components } from "@/types/api";

type Init = { params?: { path?: { id?: string } }; body?: unknown } | undefined;
type Profile = NonNullable<components["schemas"]["AdminUserProfile"]["profile"]>;

/** A full profile, as the server's `profile.v1` (the contract types the `$defs` as required, which the wire never sends). */
const FULL_PROFILE = {
  schema: "profile.v1",
  role_families: ["engineering"],
  target_titles: ["Backend engineer", "Platform engineer"],
  seniority: "senior",
  years_experience: 8,
  skills: [
    { name: "Go", years: 6, level: "expert" },
    { name: "PostgreSQL", level: "advanced" },
  ],
  leadership: { people_managed: 3, years: 2 },
  domains: ["fintech", "payments"],
  languages: [
    { code: "es", level: "native" },
    { code: "en", level: "C1" },
  ],
  location: { country: "CL", city: "Santiago" },
  work_modes: ["remote", "hybrid"],
  employment_types: ["employee"],
  min_salary: { amount: 4500, currency: "USD", period: "month", basis: "gross" },
  include_no_salary: false,
  exclude_keywords: ["crypto", "gambling"],
} as unknown as Profile;

/** The seeded account that has a profile; every other seeded account has none, so the card's empty state is reachable. */
const WITH_PROFILE = "valentina.rojas@example.test";

/** `POST /v1/admin/users/{id}/profile`: a reason is required (400 before anything is read), an unknown id is 404. */
function handleOpenProfile(init: Init): components["schemas"]["AdminUserProfile"] {
  requireAdmin();
  validReason(init?.body as components["schemas"]["AdminUserReason"] | undefined);
  const user = findUser(init?.params?.path?.id ?? "");
  return { profile: user.row.email === WITH_PROFILE ? FULL_PROFILE : null };
}

/** The route this module backs, merged into the stand-in's route table by `index.ts`. */
export const adminProfileRoutes: Record<string, (init: Init) => unknown> = {
  "POST /v1/admin/users/{id}/profile": handleOpenProfile,
};
