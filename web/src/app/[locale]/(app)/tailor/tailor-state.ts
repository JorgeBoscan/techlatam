import { ApiError } from "@/lib/api-client";
import { type Tailoring, tailoringConsentIsCurrent, type TailoringState } from "@/lib/queries/tailor";

/** A page state the render does not draw, built from the AI run's cards (FR-009). */
export type TailorCard =
  "loading" | "noCv" | "used" | "budget" | "paused" | "unavailable" | "error" | "notFound" | "running";

/** What the page shows: the result as drawn, the consent card, or one of the state cards. */
export type TailorScreen = "result" | "consent" | TailorCard;

/** The refusal reasons the server gives (`error.code`) as the screen that explains each one. */
const SCREEN_BY_CODE: Record<string, TailorScreen> = {
  no_consent: "consent",
  used: "used",
  no_cv_content: "noCv",
  budget: "budget",
  paused: "paused",
  service_paused: "paused",
  running: "running",
  unavailable: "unavailable",
  not_found: "notFound",
};

/** An answer from the server names its reason; anything else (a network failure, a 5xx) is a plain error. */
export function screenForError(error: unknown): TailorScreen {
  if (!(error instanceof ApiError)) return "error";
  return Object.hasOwn(SCREEN_BY_CODE, error.code) ? (SCREEN_BY_CODE[error.code] ?? "error") : "error";
}

/** `limit` is absent when the account has no cap (an admin): nothing is ever used up. */
export function tailoringsLeft(allowance: Tailoring["allowance"]): number | undefined {
  return allowance.limit === undefined ? undefined : Math.max(allowance.limit - allowance.used, 0);
}

/** The server's own order: consent, then the allowance, then the stored CV. Only then is a run allowed. */
export function screenForState(state: TailoringState): TailorScreen | "ready" {
  if (!tailoringConsentIsCurrent(state)) return "consent";
  if (tailoringsLeft(state.allowance) === 0) return "used";
  return state.has_cv_content ? "ready" : "noCv";
}

export interface RunStatus {
  readonly hasResult: boolean;
  readonly pending: boolean;
  readonly error: unknown;
}

/**
 * One table for the page. What the run itself says wins (a result, a run in flight, a refusal); until a run has
 * started the state read decides, and "ready" is only the instant before the run starts, so it reads as loading.
 */
export function tailorScreen(state: TailoringState, run: RunStatus): TailorScreen {
  if (run.hasResult) return "result";
  if (run.pending) return "loading";
  if (run.error) return screenForError(run.error);
  const fromState = screenForState(state);
  return fromState === "ready" ? "loading" : fromState;
}
