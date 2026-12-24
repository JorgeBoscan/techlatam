import { handleGetAdminMetrics } from "@/lib/api-mock/admin";
import { cvStatisticsUsageFixture } from "@/lib/api-mock/cv-statistics";
import { ApiError } from "@/lib/api-mock/errors";
import {
  operationsFixture,
  productFixture,
  trafficFixture,
  type UsageDays,
  type UsageShape,
} from "@/lib/api-mock/fixtures/usage";
import { getMockRole } from "@/lib/api-mock/role";
import type { components } from "@/types/api";

/**
 * The e2e and design runs pick the Usage page's state through this sessionStorage key, written before the first load:
 * `alerts`, `noAws`, `empty` and `small` are the fixtures' shapes; `error` answers 500 and `loading` never answers. The
 * CV statistics tab also answers `few`, `empty`, `applicantsUnderK`, `dominated` and `paired` (`api-mock/cv-statistics.ts`).
 */
export const MOCK_ADMIN_USAGE_KEY = "tl.mockAdminUsage";

const SHAPES: ReadonlySet<string> = new Set<UsageShape>(["default", "alerts", "noAws", "empty", "small"]);

function variantName(): string | null {
  if (typeof window === "undefined") return null;
  try {
    return window.sessionStorage.getItem(MOCK_ADMIN_USAGE_KEY);
  } catch {
    return null;
  }
}

type Init = { params?: { query?: { days?: number } } } | undefined;

/** The chosen state's failure, if it is one: a never-answering request (loading) or an error. */
function induced(name: string | null): Promise<never> | null {
  if (name === "error") throw new ApiError(500, "internal", "Induced mock failure.");
  return name === "loading" ? new Promise<never>(() => undefined) : null;
}

const shapeOf = (name: string | null): UsageShape =>
  name !== null && SHAPES.has(name) ? (name as UsageShape) : "default";

/** The answer for one tab: admins only (a user session gets 403), then the chosen state's figures for `days`. */
function answer(init: Init, build: (days: UsageDays, shape: UsageShape) => unknown): unknown {
  if (getMockRole() !== "admin") throw new ApiError(403, "forbidden", "Admins only.");
  const name = variantName();
  const pending = induced(name);
  if (pending) return pending;
  const days = init?.params?.query?.days;
  if (days !== 7 && days !== 30 && days !== 90) throw new ApiError(400, "invalid_range", "Use days 7, 30 or 90.");
  return build(days, shapeOf(name));
}

/** The routes this module backs, merged into the stand-in's route table by `index.ts`. */
export const adminUsageRoutes: Record<string, (init: Init) => unknown> = {
  "GET /v1/admin/usage/operations": (init) => answer(init, operationsFixture),
  "GET /v1/admin/usage/traffic": (init) => answer(init, trafficFixture),
  "GET /v1/admin/usage/product": (init) => answer(init, productFixture),
  "GET /v1/admin/usage/cv-statistics": (init) => answer(init, (days) => cvStatisticsUsageFixture(days, variantName())),
  // The Overview's answer goes through `withHiddenWeekly`, its one state that lives here.
  "GET /v1/admin/metrics": () => withHiddenWeekly(handleGetAdminMetrics()),
};

type AdminMetrics = components["schemas"]["AdminMetrics"];

/**
 * The Overview's `hidden-weekly` state (the key `tl.mockAdminMetrics`, whose own variants the Overview's mock owns): the
 * loaded figures with the weekly-active people hidden, total, web and MCP all under k (an any-channel count under k hides the channel counts under it, as the server does). `index.ts` runs every
 * Overview answer through this.
 */
export function withHiddenWeekly(metrics: AdminMetrics): AdminMetrics {
  let name: string | null = null;
  try {
    name = typeof window === "undefined" ? null : window.sessionStorage.getItem("tl.mockAdminMetrics");
  } catch {
    name = null;
  }
  if (name !== "hidden-weekly") return metrics;
  return { ...metrics, weekly_active: { total: { lt: 5 }, web: { lt: 5 }, mcp: { lt: 5 } } };
}
