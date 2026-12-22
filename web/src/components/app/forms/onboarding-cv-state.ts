import { ApiError } from "@/lib/api-client";
import { type AIRunState, consentIsCurrent } from "@/lib/queries/ai-run";

import { type ProfileFormValues } from "./profile-document";

// The CV card's states (`CvUpload.dc.html`): consent, choose, reading, done, bad file, failed, paused; `loading` is the
// moment before `GET /v1/ai-run` answers, which the render does not draw.

export type CvStep = "loading" | "consent" | "choose" | "reading" | "done" | "badfile" | "failed" | "paused";

/** Where a refused or failed read leaves the card. `retry` is whether "Try again" can help. */
export type CvOutcome =
  { step: "badfile" | "paused" | "consent" } | { step: "failed"; retry: boolean; why: "used" | "blocked" | "other" };

/** The AI run states in which no CV can be read, whoever asks: the kill switch and a spent budget, or no AI at all. */
const PAUSED_STATES: readonly AIRunState["state"][] = ["paused", "unavailable"];
/** The 503 reasons of the AI run: the service-wide "no AI now" answers. */
const PAUSED_CODES = ["paused", "budget", "unavailable"];
/** The 403 reasons a retry cannot fix (the cap, the gate for a finished profile, the CV cooldown). */
const BLOCKED_CODES = ["used", "not_eligible", "new_account_cap", "cv_cooldown"];

/**
 * The step a card opens at, from `GET /v1/ai-run`: paused before any read when AI is off; the consent when it is not
 * current; otherwise the file. A state that cannot be read counts as paused, so the other three ways stay in front.
 */
export function initialStep(query: { isPending: boolean; isError: boolean; data: AIRunState | undefined }): CvStep {
  if (query.isPending) return "loading";
  if (query.isError || query.data === undefined) return "paused";
  if (PAUSED_STATES.includes(query.data.state)) return "paused";
  return consentIsCurrent(query.data) ? "choose" : "consent";
}

/** What a refusal of the server means for the card, by status and `error.code`. */
function refusalOutcome(status: number, code: string): CvOutcome {
  if (status === 413 || status === 415) return { step: "badfile" };
  if (status === 503 && PAUSED_CODES.includes(code)) return { step: "paused" };
  if (status === 403 && code === "no_consent") return { step: "consent" };
  if (status === 403 && BLOCKED_CODES.includes(code)) {
    return { step: "failed", retry: false, why: code === "used" ? "used" : "blocked" };
  }
  return { step: "failed", retry: true, why: "other" };
}

/** What a failed `POST /v1/ai-run/cv?save=false` means for the card; anything but a refusal is a failed read. */
export function outcomeOf(error: unknown): CvOutcome {
  if (!(error instanceof ApiError)) return { step: "failed", retry: true, why: "other" };
  return refusalOutcome(error.status, error.code);
}

/**
 * The form after a read: each field the CV gave replaces the form's, a field it left empty keeps what the person had
 * ("merged over the current form"). The person edits the result before Continue.
 */
export function mergeCvIntoForm(current: ProfileFormValues, fromCv: ProfileFormValues): ProfileFormValues {
  const pick = <T extends string | string[]>(own: T, cv: T): T => (cv.length > 0 ? cv : own);
  return {
    role_families: pick(current.role_families, fromCv.role_families),
    target_titles: pick(current.target_titles, fromCv.target_titles),
    seniority: pick(current.seniority, fromCv.seniority),
    years_experience: pick(current.years_experience, fromCv.years_experience),
    skills: pick(current.skills, fromCv.skills),
    languages: pick(current.languages, fromCv.languages),
  };
}
