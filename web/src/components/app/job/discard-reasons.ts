import type { components } from "@/types/api";

/** The contract's `DiscardReason` enum (api/openapi.yaml): the stable keys sent as `reason` and used for labels. */
export type DiscardReason = components["schemas"]["DiscardReason"];

/** The eight reasons of DiscardDialog.dc.html, in its order. `satisfies` fails the build on a key the contract lacks. */
export const DISCARD_REASONS = [
  "salary",
  "role",
  "seniority",
  "skills",
  "location",
  "company",
  "applied_elsewhere",
  "other",
] as const satisfies readonly DiscardReason[];
