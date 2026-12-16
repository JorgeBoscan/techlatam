import { e2eValue, isE2eFlag } from "@/lib/api-mock/e2e-flags";
import { ApiError } from "@/lib/api-mock/errors";
import { getMockRole } from "@/lib/api-mock/role";
import type { components } from "@/types/api";

type Factor = components["schemas"]["AdminSecondFactor"];
type State = Factor["state"];

/** The stand-in's one secret and the one code that is right (the real API checks RFC 6238 codes). */
export const MOCK_FACTOR_SECRET = "JBSWY3DPEHPK3PXP";
export const MOCK_FACTOR_CODE = "123456";
const OFFLINE = "tl.e2eFactorOffline";
const MAX_WRONG = 5;
const LOCK_MS = 15 * 60_000;

interface FactorWorld {
  state: State;
  wrong: number;
  lockedUntil: number;
}

/**
 * `localStorage.tl.e2eSecondFactor` (e2e build only, like `tl.e2eRole`) seeds the admin's state: `none`, `pending`,
 * `required` (a new sign-in), `locked`; anything else is `verified`, so every other admin spec runs as before.
 * `tl.e2eFactorOffline = "1"` makes the code calls answer 503, `"enrol"` makes the enrol call do so, `"me"` leaves the factor out of `GET /v1/me` (the error states).
 */
function seed(): State {
  const value = e2eValue("tl.e2eSecondFactor");
  return value === "none" || value === "pending" || value === "required" || value === "locked" ? value : "verified";
}

const world: FactorWorld = { state: "verified", wrong: 0, lockedUntil: 0 };
setMockSecondFactor(seed()); // a seeded `locked` lasts the full lock too

/** A unit test's way into any state; a `locked` one lasts the full lock. */
export function setMockSecondFactor(state: State): void {
  world.state = state;
  world.wrong = 0;
  world.lockedUntil = state === "locked" ? Date.now() + LOCK_MS : 0;
}

export function resetMockSecondFactor(): void {
  setMockSecondFactor(seed());
}

/** "A new sign-in": this session is no longer verified (the e2e's control, and a 12-hour expiry in the real API). */
export function expireMockSecondFactor(): void {
  if (world.state === "verified") setMockSecondFactor("required");
}

function current(): Factor {
  if (world.state === "locked" && Date.now() >= world.lockedUntil) setMockSecondFactor("required");
  return world.state === "locked"
    ? { state: "locked", locked_until: new Date(world.lockedUntil).toISOString() }
    : { state: world.state };
}

/** `GET /v1/me`'s `admin_second_factor`: for an admin session only. */
export function mockSecondFactorForMe(): { admin_second_factor?: Factor } {
  if (e2eValue(OFFLINE) === "me") return {}; // the state cannot be read: the field is left out
  return getMockRole() === "admin" ? { admin_second_factor: current() } : {};
}

/** Every admin route but the three second-factor ones: refused until this session is verified, as the server does. */
export function guardAdminCall(path: string): void {
  if (!path.startsWith("/v1/admin/") || path.startsWith("/v1/admin/second-factor/")) return;
  if (getMockRole() !== "admin") return; // the handler's own `forbidden` answers a user session
  const { state } = current();
  if (state === "verified") return;
  const code = state === "none" || state === "pending" ? "second_factor_enrolment_required" : "second_factor_required";
  throw new ApiError(403, code, "Second factor needed.");
}

function wrongCode(): never {
  world.wrong += 1;
  if (world.wrong >= MAX_WRONG) {
    world.state = "locked";
    world.lockedUntil = Date.now() + LOCK_MS;
  }
  throw new ApiError(400, "invalid_code", "That code is not valid.");
}

function present(body: unknown, from: State): undefined {
  if (isE2eFlag(OFFLINE)) throw new ApiError(503, "unavailable", "Induced mock failure.");
  const { state } = current();
  if (state === "locked") throw new ApiError(429, "second_factor_locked", "Too many wrong codes.");
  if (state !== from) {
    const code = from === "pending" ? "second_factor_not_pending" : "second_factor_enrolment_required";
    throw new ApiError(409, code, "Not in the right step.");
  }
  if ((body as { code?: string } | undefined)?.code !== MOCK_FACTOR_CODE) wrongCode();
  setMockSecondFactor("verified");
  return undefined;
}

type Init = { body?: unknown } | undefined;

/** The routes this module backs, merged into the stand-in's route table by `index.ts`. */
export const secondFactorRoutes: Record<string, (init: Init) => unknown> = {
  "POST /v1/admin/second-factor/enrol": () => {
    if (e2eValue(OFFLINE) === "enrol") throw new ApiError(503, "unavailable", "Induced mock failure.");
    const { state } = current();
    if (state !== "none" && state !== "pending") {
      throw new ApiError(409, "second_factor_already_enrolled", "A second factor is already set up.");
    }
    world.state = "pending";
    const uri = `otpauth://totp/techlatam:admin.sample%40example.test?secret=${MOCK_FACTOR_SECRET}&issuer=techlatam`;
    return { secret: MOCK_FACTOR_SECRET, otpauth_uri: uri };
  },
  "POST /v1/admin/second-factor/confirm": (init) => {
    present(init?.body, "pending");
  },
  "POST /v1/admin/second-factor/verify": (init) => {
    present(init?.body, "required");
  },
};
