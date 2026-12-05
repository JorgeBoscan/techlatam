import { type ApplicationsPageState, type ApplicationsView, DEFAULT_APPLICATIONS_STATE } from "./types";

const VIEWS: readonly ApplicationsView[] = ["board", "list"];

/** `localStorage.tl.applicationsView` (T085: "a stored preference"), same try/catch discipline as `i18n/theme.ts`'s `readStoredTheme`. */
const VIEW_STORAGE_KEY = "tl.applicationsView";

export function readStoredView(): ApplicationsView | undefined {
  try {
    const value = window.localStorage.getItem(VIEW_STORAGE_KEY);
    return value === "board" || value === "list" ? value : undefined;
  } catch {
    return undefined;
  }
}

export function storeView(view: ApplicationsView): void {
  try {
    window.localStorage.setItem(VIEW_STORAGE_KEY, view);
  } catch {
    // Storage unavailable: the choice simply isn't persisted this session.
  }
}

/**
 * Parses My applications' URL query parameters into state (T084/T085:
 * both controls, and the view switch, "survive... a reload"). An
 * unrecognised value (a hand-edited URL) falls back to `fallbackView`
 * rather than crashing — the same defensive stance `today-url-state.ts`
 * takes with a URL, which is untrusted input like any other.
 */
export function parseApplicationsUrlState(
  params: URLSearchParams,
  fallbackView: ApplicationsView,
): ApplicationsPageState {
  const rawView = params.get("view");
  const view = VIEWS.find((candidate) => candidate === rawView) ?? fallbackView;
  return {
    view,
    q: params.get("q") ?? DEFAULT_APPLICATIONS_STATE.q,
    showClosed: params.get("show_closed") !== "0",
  };
}

/** The inverse of `parseApplicationsUrlState` — only non-default values are written, so a plain `/applications` stays plain. */
export function applicationsStateToSearch(state: ApplicationsPageState): string {
  const params = new URLSearchParams();
  if (state.view !== DEFAULT_APPLICATIONS_STATE.view) params.set("view", state.view);
  if (state.q) params.set("q", state.q);
  // The default is shown, so any non-default value is hidden.
  if (state.showClosed !== DEFAULT_APPLICATIONS_STATE.showClosed) params.set("show_closed", "0");
  const search = params.toString();
  return search ? `?${search}` : "";
}
