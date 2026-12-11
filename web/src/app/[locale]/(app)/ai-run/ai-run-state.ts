import { ApiError } from "@/lib/api-client";
import { type AIRunResult, type AIRunState, consentIsCurrent } from "@/lib/queries/ai-run";

// What the AI run page shows, decided from what the server said. A card is never chosen by guessing: it comes from the
// server's `state`, from `cv` (the cooldown date and the correction window), or from the `error.code` of a refusal.

/** The cards of AIRunStates.dc.html, plus the two the design has no render for (`unavailable`, `noMatches`) and `failed`. */
export type StateCard =
  "used" | "paused" | "cooldown" | "correction" | "unreadable" | "running" | "unavailable" | "noMatches" | "failed";

const CARD_BY_STATE: Partial<Record<AIRunState["state"], StateCard>> = {
  used: "used",
  paused: "paused",
  running: "running",
  failed: "failed",
  unavailable: "unavailable",
  no_matches: "noMatches",
};

/** A refusal's `error.code` (the contract's AIRunRefused reasons, plus the kill switch) as the card that explains it. */
const CARD_BY_CODE: Record<string, StateCard> = {
  used: "used",
  paused: "paused",
  budget: "paused",
  service_paused: "paused",
  cv_cooldown: "cooldown",
  unreadable_cv: "unreadable",
  running: "running",
  unavailable: "unavailable",
  no_matches: "noMatches",
};

export type Refusal =
  | { readonly kind: "card"; readonly card: StateCard }
  | { readonly kind: "file"; readonly error: "tooBig" | "wrongType" }
  | { readonly kind: "other" };

/** What a failed request means for the page: a card, a message under the file, or a plain "something went wrong". */
export function refusalOf(error: unknown): Refusal {
  if (!(error instanceof ApiError)) return { kind: "other" };
  if (error.status === 413) return { kind: "file", error: "tooBig" };

  const card = Object.hasOwn(CARD_BY_CODE, error.code) ? CARD_BY_CODE[error.code] : undefined;
  if (card) return { kind: "card", card };
  if (error.status === 415) return { kind: "file", error: "wrongType" };
  return { kind: "other" };
}

export interface PageCards {
  /** Cards, top to bottom, under the header. */
  readonly cards: readonly StateCard[];
  readonly showConsent: boolean;
  readonly showUpload: boolean;
}

function today(now: Date): string {
  return now.toISOString().slice(0, 10);
}

/** Whether the CV part can't be replaced yet: the server named a date, and it has not come. */
export function inCooldown(state: AIRunState, now: Date): boolean {
  const next = state.cv.next_upload_on;
  return next !== undefined && next > today(now);
}

export function inCorrectionWindow(state: AIRunState, now: Date): boolean {
  const until = state.cv.correction_until;
  return until !== undefined && Date.parse(until) > now.getTime();
}

interface Inputs {
  readonly state: AIRunState;
  readonly now: Date;
  /** The newest answer for the ranking being followed: `failed` and `done` are known before the state is read again. */
  readonly rankingStatus?: AIRunResult["status"] | undefined;
  /** A refusal from this visit's own request (a CV that could not be read, a run the server refused). */
  readonly refusal?: StateCard | undefined;
}

function primaryCard({ state, rankingStatus, refusal }: Inputs): StateCard | undefined {
  if (refusal) return refusal;
  if (rankingStatus === "failed") return "failed";

  return CARD_BY_STATE[state.state];
}

/** The page's cards for one state of the server (every `reason` of the WP: one function, so one table to test). */
export function pageCards(input: Inputs): PageCards {
  const { state, now } = input;
  const primary = primaryCard(input);
  const cooldown = primary === undefined && state.state === "available" && inCooldown(state, now);
  const cards: StateCard[] = [];
  if (inCorrectionWindow(state, now)) cards.push("correction");
  if (primary) cards.push(primary);
  else if (cooldown) cards.push("cooldown");
  const canRun = state.state === "available" || state.state === "failed";
  return {
    cards,
    showConsent: canRun && !consentIsCurrent(state),
    showUpload: state.state === "available" && primary === undefined && !cooldown,
  };
}
