// A one-time mark that this tab has just signed in, so the signed-in area can send a user with onboarding unfinished
// to their first unfinished step once, instead of Today (onboarding-steps.ts, signInLanding). In sessionStorage: this
// tab only, and taken (deleted) on the first read, so later visits to Today stay on Today.
const KEY = "techlatam.just-signed-in";

export function markSignedIn(): void {
  sessionStorage.setItem(KEY, "1");
}

/** Whether the mark is there, without taking it (safe during prerender, where there is no sessionStorage). */
export function hasSignedInMark(): boolean {
  return typeof sessionStorage !== "undefined" && sessionStorage.getItem(KEY) !== null;
}

export function takeSignedInMark(): boolean {
  const marked = sessionStorage.getItem(KEY) !== null;
  sessionStorage.removeItem(KEY);
  return marked;
}
