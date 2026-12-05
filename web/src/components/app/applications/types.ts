import type { components } from "@/types/api";

import type { ApplicationStatus } from "./status";

type Job = components["schemas"]["Job"];

/** One row of `useApplications`' result (`lib/queries/applications.ts`) — what the board's columns and the list's groups both partition. */
export interface ApplicationEntry {
  readonly job: Job;
  readonly status: ApplicationStatus;
}

/** T085: the desktop-only List/Board switch. Forced to "list" on a phone viewport regardless of this value — see `use-applications-view.ts`. */
export type ApplicationsView = "board" | "list";

/** T084/T085: the whole of My applications' query-relevant state — search, Show closed, and the view switch. */
export interface ApplicationsPageState {
  readonly view: ApplicationsView;
  readonly q: string;
  readonly showClosed: boolean;
}

/** Show closed starts ticked: Applications.dc.html's checkbox is `checked`, and its reference shows the Closed column. */
export const DEFAULT_APPLICATIONS_STATE: ApplicationsPageState = {
  view: "board",
  q: "",
  showClosed: true,
};
