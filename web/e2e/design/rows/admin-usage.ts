import type { Page } from "@playwright/test";

import {
  openOverviewHiddenWeekly,
  openUsage,
  type UsageRangeDays,
  type UsageTab,
  type UsageVariant,
} from "../lib/admin";
import type { ScreenRow, ScreenState } from "../lib/rows";

// docs/design/pages/AdminUsage.dc.html: three tabs (Operations, Traffic, Product), a range of 7, 30 or 90 days, and the
// states the source draws (loading, error, empty, warnings). The reference shots are the 7-day Operations tab. States no
// render draws are built from the same tokens: spend with no AWS figure, every people count under k, the Overview with
// its weekly figures under k. The stand-in API picks the state (`sessionStorage.tl.mockAdminUsage`).
const state = (
  name: string,
  options: { variant?: UsageVariant; tab?: UsageTab; range?: UsageRangeDays } = {},
): ScreenState => ({
  name,
  prepare: async (page: Page): Promise<void> => {
    await openUsage(page, options);
  },
});

const row: ScreenRow = {
  screen: "admin-usage",
  design: "AdminUsage.dc.html",
  checklist: "AdminUsage.md",
  reference: "AdminUsage.png",
  route: "/en/admin/usage",
  states: [
    state("default"),
    state("ops-30", { range: 30 }),
    state("ops-90", { range: 90 }),
    state("alerts", { variant: "alerts" }),
    state("no-aws", { variant: "noAws" }),
    state("small", { variant: "small" }),
    state("empty", { variant: "empty" }),
    state("loading", { variant: "loading" }),
    state("error", { variant: "error" }),
    state("traffic", { tab: "Traffic" }),
    state("traffic-30", { tab: "Traffic", range: 30 }),
    state("traffic-90", { tab: "Traffic", range: 90 }),
    state("traffic-empty", { tab: "Traffic", variant: "empty" }),
    state("product", { tab: "Product" }),
    state("product-30", { tab: "Product", range: 30 }),
    state("product-90", { tab: "Product", range: 90 }),
    state("product-small", { tab: "Product", variant: "small" }),
    state("product-empty", { tab: "Product", variant: "empty" }),
    {
      name: "overview-hidden-weekly",
      prepare: async (page: Page): Promise<void> => {
        await openOverviewHiddenWeekly(page);
      },
    },
  ],
};

export default row;
