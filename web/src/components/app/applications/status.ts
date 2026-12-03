import type { components } from "@/types/api";

export type ApplicationStatus = components["schemas"]["ApplicationStatus"];

/**
 * The one definition of the five statuses' display order (T081): the
 * contract's own `ApplicationStatus` enum order (`api/openapi.yaml`),
 * used to drive the board's columns (T082), the list's groups (T083)
 * and the detail view's `<select>` (`job-status-select.tsx`) alike. Two
 * screens each inventing their own order is exactly how the board and
 * the list start disagreeing — see this file's own `applications/`
 * placement: every screen that needs the order imports it from here,
 * none redeclares it.
 *
 * `closed` covers both "rejected" and "discarded" (F9) — the contract
 * has one `closed` value and no sub-state, so the UI does not invent
 * one either; a job that was rejected and a job the user discarded look
 * identical here, which is the deliberate T081 decision, not an
 * oversight.
 *
 * Transitions are any-status-to-any-status (`data-model.md`): nothing
 * in this module or its consumers restricts which status can follow
 * which.
 */
export const APPLICATION_STATUS_ORDER: readonly ApplicationStatus[] = [
  "saved",
  "applied",
  "interview",
  "offer",
  "closed",
];
