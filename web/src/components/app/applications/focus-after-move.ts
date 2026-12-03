/**
 * T082's edge case: "focus after a move... losing focus to the document
 * body after every move makes the board unusable by keyboard." Moving a
 * card to another status re-parents it into a different column's DOM
 * subtree — a different React parent, so this is a real unmount-in-A /
 * mount-in-B, not a re-render React can keep the same node across. There
 * is no DOM node to hand focus back to directly; this is how the new
 * card (same job id, new column) finds out it is the one that should
 * take focus once it mounts.
 *
 * A single pending id, not a queue: at most one keyboard-driven move is
 * ever in flight at a time (the menu that triggered it is closed before
 * the next one can open) — see `application-status-menu.tsx`. A second,
 * unrelated move started while this one is still settling would
 * overwrite the pending id; that is an accepted, narrow limitation
 * (single-user, single-tab, one move at a time in practice), not
 * something this module tries to queue.
 */
let pendingFocusJobId: string | null = null;

export function markPendingFocus(jobId: string): void {
  pendingFocusJobId = jobId;
}

/** True exactly once per `markPendingFocus` call, for the matching id — calling this clears the pending id so a later, unrelated mount of the same card doesn't re-steal focus. */
export function consumePendingFocus(jobId: string): boolean {
  if (pendingFocusJobId === jobId) {
    pendingFocusJobId = null;
    return true;
  }
  return false;
}
