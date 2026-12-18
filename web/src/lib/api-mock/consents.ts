import { isE2eFlag } from "@/lib/api-mock/e2e-flags";
import { ApiError } from "@/lib/api-mock/errors";
import type { components, operations } from "@/types/api";

type ListConsentsResponse = operations["listMyConsents"]["responses"][200]["content"]["application/json"];

/**
 * `GET /v1/me/consents`: the stand-in's records (`ai-run.ts` keeps them with the AI run's world), newest first.
 * `localStorage.tl.e2eConsentsFail = "1"` (e2e build only, like the other `tl.e2e*` flags) makes it answer 500: the
 * Privacy center's history-error state (v1-33 screenshots).
 */
export function handleListMyConsents(records: readonly components["schemas"]["ConsentRecord"][]): ListConsentsResponse {
  if (isE2eFlag("tl.e2eConsentsFail")) throw new ApiError(500, "internal", "The consent history could not be read.");
  return { consents: [...records].sort((a, b) => b.created_at.localeCompare(a.created_at)) };
}
