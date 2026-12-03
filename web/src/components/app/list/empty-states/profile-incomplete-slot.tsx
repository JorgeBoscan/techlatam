import type { ReactElement, ReactNode } from "react";

/**
 * T070's named slot for WP13's missing-profile explanation (FR-031:
 * "tell the user what is missing and how to finish it"). WP13 is not
 * one of this WP's dependencies and its onboarding component had not
 * landed in this lane at the time of writing — confirmed with `find`,
 * not assumed. Per the WP14 prompt ("define a named slot ... rendering
 * nothing when empty ... the slot is your deliverable; the component
 * that fills it is WP13's, so neither WP edits the other's files"),
 * this component IS that slot: `JobList`'s `missingProfileExplanation`
 * prop is threaded straight through to `explanation` below and rendered
 * at the position `TodayEmpty.dc.html`'s "no profile yet" card
 * occupies. Nobody has written WP13's explanation into this lane yet,
 * so `explanation` is left `undefined` at every call site today and
 * this renders nothing — not a placeholder message, which would be a
 * second, competing explanation of the same thing.
 */
export function ProfileIncompleteSlot({ explanation }: { readonly explanation?: ReactNode }): ReactElement {
  return <div data-testid="profile-incomplete-slot">{explanation ?? null}</div>;
}
