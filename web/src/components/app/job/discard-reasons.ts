/** The eight reasons of DiscardDialog.dc.html, as the stable keys sent to the API (`reason`) and used for labels. */
export const DISCARD_REASONS = [
  "salary",
  "role",
  "seniority",
  "skills",
  "location",
  "company",
  "applied_elsewhere",
  "other",
] as const;

export type DiscardReason = (typeof DISCARD_REASONS)[number];
