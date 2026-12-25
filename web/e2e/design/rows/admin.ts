import { expect, type Page } from "@playwright/test";

import { type AdminVariant, openAdmin } from "../lib/admin";
import type { ScreenRow, ScreenState } from "../lib/rows";
import { skipWhen } from "../lib/skip";

// docs/design/pages/Admin.dc.html: the page (loaded) and the shell's two menu states (`acctOpen` on desktop, `menuOpen`
// on a phone), which show the admin-only "Admin (admins only)" item. Built on top of it, from the same tiles and text
// styles (no render draws them): empty (a fresh database), AWS spend not available, paused (by configuration: the cause
// line, no button), the cost-ceiling trip (the cause line and "Resume service", v1-39), and the load error.
const isPhone = (page: Page): boolean => (page.viewportSize()?.width ?? 0) <= 640;

const variant = (name: string, which: AdminVariant): ScreenState => ({
  name,
  prepare: async (page: Page): Promise<void> => {
    await openAdmin(page, which);
  },
});

// More accounts today than the burst threshold: the overview's sign-up burst warning (no render draws it; it is built
// from the status pill's warning tokens). The default state above is the same page with the warning off.
const burst: ScreenState = {
  name: "burst",
  prepare: async (page: Page): Promise<void> => {
    await page.goto("/en/admin");
    await page.evaluate(() => {
      window.localStorage.setItem("tl.e2eRole", "admin");
      window.sessionStorage.setItem("tl.mockAdminMetrics", "burst");
    });
    await page.reload();
    await expect(page.getByTestId("signup-burst")).toBeVisible();
    await page.evaluate(() => document.fonts.ready);
  },
};

// v1-25: two sources switched off in the data (one with its note), and the failure dialog behind a Partial chip. No
// render draws either; both are built from the ingestion table's chips and the Re-run dialog's frame.
const disabled: ScreenState = {
  name: "disabled",
  prepare: async (page: Page): Promise<void> => {
    await page.goto("/en/admin");
    await page.evaluate(() => {
      window.localStorage.setItem("tl.e2eRole", "admin");
      window.sessionStorage.setItem("tl.mockAdminMetrics", "disabled");
    });
    await page.reload();
    await expect(page.getByText("Paused while the tenants")).toBeVisible();
    await page.evaluate(() => document.fonts.ready);
  },
};

// v1-39: an open cost-ceiling trip (`tl.e2eCeilingTrip`, the stand-in): the cause line with "Resume service". No render
// draws either; both are built from the burst notice's warning tokens and the page secondary button.
const tripped = (name: string, flag: "1" | "both", expectText: string): ScreenState => ({
  name,
  prepare: async (page: Page): Promise<void> => {
    await openAdmin(page); // the admin role, stored for the reload below
    await page.evaluate((value) => {
      window.localStorage.setItem("tl.e2eCeilingTrip", value);
    }, flag);
    await page.reload();
    await expect(page.getByTestId("pause-cause")).toContainText(expectText);
    await page.evaluate(() => document.fonts.ready);
  },
});

const ceilingTrip = tripped("ceilingTrip", "1", "Paused at the cost ceiling");
// Both causes at once: the ceiling line with its button, and the line saying the manual pause stays.
const bothCauses = tripped("bothCauses", "both", "Also paused by configuration");

const failuresDialog: ScreenState = {
  name: "failuresDialog",
  prepare: async (page: Page): Promise<void> => {
    await openAdmin(page);
    await page.getByRole("button", { name: /Partial: see the failures of Get on Board/ }).click();
    await expect(page.getByRole("dialog").getByText("And 10 more.")).toBeVisible();
    await page.evaluate(() => document.fonts.ready);
  },
};

const row: ScreenRow = {
  screen: "admin",
  design: "Admin.dc.html",
  checklist: "Admin.md",
  reference: "Admin.png",
  route: "/en/admin",
  states: [
    {
      name: "default",
      prepare: async (page: Page): Promise<void> => {
        await openAdmin(page);
      },
    },
    variant("empty", "empty"),
    variant("noAws", "no-aws"),
    {
      name: "paused",
      prepare: async (page: Page): Promise<void> => {
        await openAdmin(page, "paused");
        await expect(page.getByTestId("pause-cause")).toHaveText(
          "Paused by configuration. Refresh configuration clears it once the data repository says paused: false.",
        );
      },
    },
    variant("error", "error"),
    burst,
    ceilingTrip,
    bothCauses,
    disabled,
    failuresDialog,
    {
      name: "acctOpen",
      prepare: async (page: Page): Promise<void> => {
        skipWhen(isPhone(page), "acctOpen is the desktop menu; the phone has menuOpen");
        await openAdmin(page);
        await page.getByRole("button", { name: /Account menu/ }).click();
        await expect(page.getByRole("menuitem", { name: "Admin (admins only)" })).toBeVisible();
      },
    },
    {
      name: "menuOpen",
      prepare: async (page: Page): Promise<void> => {
        skipWhen(!isPhone(page), "menuOpen is the phone drawer; desktop has acctOpen");
        await openAdmin(page);
        await page.getByRole("button", { name: "Open menu" }).first().click();
        await expect(page.getByRole("link", { name: "Admin (admins only)" })).toBeVisible();
      },
    },
  ],
};

export default row;
