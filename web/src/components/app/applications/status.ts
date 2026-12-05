import type { components } from "@/types/api";

export type ApplicationStatus = components["schemas"]["ApplicationStatus"];

/**
 * The one definition of the six statuses' display order (T081): the
 * contract's own `ApplicationStatus` enum order (`api/openapi.yaml`),
 * used to drive the board's columns (T082), the list's groups (T083)
 * and the detail view's `<select>` (`job-status-select.tsx`) alike. Two
 * screens each inventing their own order is exactly how the board and
 * the list start disagreeing — see this file's own `applications/`
 * placement: every screen that needs the order imports it from here,
 * none redeclares it.
 *
 * Seven statuses in all: `new` (no status set, so never a column) and these six.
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
  "rejected",
  "discarded",
];

/** The five columns (board) and groups (list) of Applications.dc.html; Closed holds rejected and discarded. */
export const APPLICATION_GROUP_ORDER = ["saved", "applied", "interview", "offer", "closed"] as const;
export type ApplicationGroup = (typeof APPLICATION_GROUP_ORDER)[number];

export function groupOf(status: ApplicationStatus): ApplicationGroup | undefined {
  if (status === "new") return undefined;
  return status === "rejected" || status === "discarded" ? "closed" : status;
}

/** The two statuses the "Show closed" toggle hides on the board and list. */
export const CLOSED_STATUSES: readonly ApplicationStatus[] = ["rejected", "discarded"];
