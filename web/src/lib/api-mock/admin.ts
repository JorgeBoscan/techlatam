import { ApiError } from "@/lib/api-mock/errors";
import { getMockRole } from "@/lib/api-mock/role";
import type { operations } from "@/types/api";

import emptyMetrics from "../../../fixtures/admin-metrics.empty.json";
import loadedMetrics from "../../../fixtures/admin-metrics.json";
import noAwsMetrics from "../../../fixtures/admin-metrics.no-aws.json";
import pausedMetrics from "../../../fixtures/admin-metrics.paused.json";

type AdminMetrics = operations["getAdminMetrics"]["responses"][200]["content"]["application/json"];

const VARIANTS = new Map<string, AdminMetrics>([
  ["empty", emptyMetrics as AdminMetrics],
  ["no-aws", noAwsMetrics as AdminMetrics],
  ["paused", pausedMetrics as AdminMetrics],
]);

/** The e2e and design runs pick a variant (or `error`) through this sessionStorage key, written before the first load. */
export const MOCK_ADMIN_VARIANT_KEY = "tl.mockAdminMetrics";

function variantName(): string | null {
  if (typeof window === "undefined") return null;
  try {
    return window.sessionStorage.getItem(MOCK_ADMIN_VARIANT_KEY);
  } catch {
    return null;
  }
}

/** `GET /v1/admin/metrics`: admins only, as the server answers (a user session gets 403). */
export function handleGetAdminMetrics(): AdminMetrics {
  if (getMockRole() !== "admin") throw new ApiError(403, "forbidden", "Admins only.");
  const name = variantName();
  if (name === "error") throw new ApiError(500, "internal", "Induced mock failure.");
  return VARIANTS.get(name ?? "") ?? (loadedMetrics as AdminMetrics);
}
