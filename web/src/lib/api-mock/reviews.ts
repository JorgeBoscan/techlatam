import { ApiError } from "@/lib/api-mock/errors";
import { getMockRole } from "@/lib/api-mock/role";
import type { components } from "@/types/api";

// The stand-in for the service review routes (v1-01): `/v1/ai-run/{id}/review*` and `GET /v1/admin/reviews`. The review
// state is one of the card's four looks, picked by a unit test (`setMockReviewState`) or by `localStorage.tl.e2eReview`
// in an e2e build (only there, like the other `tl.e2e*` flags). The admin figures have a loaded and an empty variant,
// picked through `sessionStorage.tl.mockAdminReviews` (`empty`, or `error` for a failure), as the metrics page does.

type ReviewState = components["schemas"]["ServiceReviewState"];
type AdminReviews = components["schemas"]["AdminReviews"];
export type MockReviewScenario = "offer" | "sent" | "locked" | "dismissed" | "none";

export const MOCK_ADMIN_REVIEWS_KEY = "tl.mockAdminReviews";
const MAX_COMMENT = 500;
const SENT: ReviewState = {
  state: "sent",
  stars: 4,
  comment: "Useful. The AI ranking found two roles I had missed.",
  updated_at: "2026-12-03T10:00:00Z",
};

let current: ReviewState | undefined;
let forced: MockReviewScenario | undefined;

function e2eScenario(): MockReviewScenario | undefined {
  if (process.env.NEXT_PUBLIC_E2E_MOCK_BUILD !== "1") return undefined;
  try {
    return (window.localStorage.getItem("tl.e2eReview") as MockReviewScenario | null) ?? undefined;
  } catch {
    return undefined;
  }
}

function seed(scenario: MockReviewScenario): ReviewState {
  return scenario === "sent" || scenario === "locked" ? { ...SENT, state: scenario } : { state: scenario };
}

function world(): ReviewState {
  current ??= seed(forced ?? e2eScenario() ?? "offer");
  return current;
}

/** A unit test's way to pick the card's state; also clears what a previous test left. */
export function setMockReviewState(scenario: MockReviewScenario): void {
  forced = scenario;
  current = seed(scenario);
}

export function resetMockReviews(): void {
  forced = undefined;
  current = undefined;
}

function handleGetReview(): ReviewState {
  return getMockRole() === "admin" ? { state: "none" } : world();
}

function validReview({ stars, comment }: components["schemas"]["ServiceReviewRequest"]): boolean {
  return Number.isInteger(stars) && stars >= 1 && stars <= 5 && (comment?.length ?? 0) <= MAX_COMMENT;
}

function handlePutReview(body: unknown): ReviewState {
  if (getMockRole() === "admin") throw new ApiError(403, "admin_no_review", "Admin accounts do not send reviews.");
  const request = body as components["schemas"]["ServiceReviewRequest"];
  if (!validReview(request)) throw new ApiError(400, "bad_request", "The request is not valid.");
  const { stars, comment } = request;
  if (world().state === "locked") throw new ApiError(409, "locked", "This month's reviews are closed.");
  const text = comment?.trim();
  current = { state: "sent", stars, ...(text ? { comment: text } : {}), updated_at: new Date().toISOString() };
  return current;
}

function handleDismiss(): undefined {
  current = { state: "dismissed" };
  return undefined;
}

const LOADED: AdminReviews = {
  all_time: { average: 4.2, count: 118 },
  this_month: { average: 4.4, count: 23 },
  with_comment_pct: 61.4,
  distribution: { "1": 4, "2": 6, "3": 18, "4": 36, "5": 54 },
  latest: [
    { stars: 5, comment: "Found three roles I would not have searched for.", date: "2026-12-09" },
    { stars: 3, comment: "Good ranking, but I wanted a salary filter.", date: "2026-12-08" },
    { stars: 4, comment: "Clear about where each job comes from.", date: "2026-12-06" },
  ],
};
const EMPTY: AdminReviews = {
  all_time: { average: 0, count: 0 },
  this_month: { average: 0, count: 0 },
  with_comment_pct: 0,
  distribution: { "1": 0, "2": 0, "3": 0, "4": 0, "5": 0 },
  latest: [],
};

function variant(): string | null {
  if (typeof window === "undefined") return null;
  try {
    return window.sessionStorage.getItem(MOCK_ADMIN_REVIEWS_KEY);
  } catch {
    return null;
  }
}

/** `GET /v1/admin/reviews`: admins only, as the server answers (a user session gets 403). */
function handleGetAdminReviews(): AdminReviews {
  if (getMockRole() !== "admin") throw new ApiError(403, "forbidden", "Admins only.");
  const name = variant();
  if (name === "error") throw new ApiError(500, "internal", "Induced mock failure.");
  return name === "empty" ? EMPTY : LOADED;
}

interface Init {
  body?: unknown;
}

/** The routes this module backs, merged into the stand-in's route table by `index.ts`. */
export const reviewRoutes: Record<string, (init: Init | undefined) => unknown> = {
  "GET /v1/ai-run/{id}/review": () => handleGetReview(),
  "PUT /v1/ai-run/{id}/review": (init) => handlePutReview(init?.body),
  "POST /v1/ai-run/{id}/review/dismiss": () => {
    handleDismiss();
  },
  "GET /v1/admin/reviews": () => handleGetAdminReviews(),
};
