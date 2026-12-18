import { expect, type Page, test } from "@playwright/test";

// Interactions of docs/design/pages/Tailoring.dc.html on the built page. The stand-in API's scenario comes from
// `localStorage.tl.e2eTailor` (api-mock/tailor.ts); every request body it receives is in `window.__tlMockRequests`.
const JOB = "00000000-0000-4000-8000-000000000005";

async function open(page: Page, scenario: string): Promise<void> {
  await page.addInitScript((value: string) => {
    window.localStorage.setItem("tl.e2eTailor", value);
  }, scenario);
  await page.goto(`/en/tailor?id=${JOB}`);
  await expect(page.getByRole("heading", { level: 1, name: "Tailor your CV" })).toBeVisible();
}

const tailorRuns = (page: Page): Promise<number> =>
  page.evaluate(() => (window.__tlMockRequests ?? []).filter((r) => r.path === "/v1/tailor/{job_id}").length);

test.describe("tailoring", () => {
  test("runs once on arrival, and Regenerate runs exactly one more", async ({ page }) => {
    await open(page, "ok");
    await expect(page.getByText("Made by AI")).toBeVisible();
    expect(await tailorRuns(page)).toBe(1);
    await page.getByRole("button", { name: "Regenerate" }).click();
    await expect.poll(() => tailorRuns(page)).toBe(2);
    await expect(page.getByText("Made by AI")).toBeVisible();
  });

  test("the back link goes to the job", async ({ page }) => {
    await open(page, "ok");
    await expect(page.getByRole("link", { name: "← Back to the job" })).toHaveAttribute("href", `/en/jobs?id=${JOB}`);
  });

  test("the contact link goes to the Privacy center", async ({ page }) => {
    await open(page, "ok");
    await expect(page.getByRole("link", { name: "Edit contact details on this device" })).toHaveAttribute(
      "href",
      "/en/privacy-center",
    );
  });

  test("Download DOCX and Download PDF each produce a file named cv-company-title", async ({ page }) => {
    await open(page, "ok");
    for (const [button, extension] of [
      ["Download DOCX", "docx"],
      ["Download PDF", "pdf"],
    ] as const) {
      const download = page.waitForEvent("download");
      await page.getByRole("button", { name: button }).click();
      const name = (await download).suggestedFilename();
      expect(name.startsWith("cv-") && name.endsWith(`.${extension}`)).toBe(true);
    }
  });

  test("the consent box starts unticked and nothing runs until it is ticked", async ({ page }) => {
    await open(page, "no_consent");
    const box = page.getByRole("checkbox", { name: "I agree to my CV content being processed this way" });
    await expect(box).not.toBeChecked();
    expect(await tailorRuns(page)).toBe(0);
    await box.click();
    await expect(page.getByText("Made by AI")).toBeVisible();
    expect(await tailorRuns(page)).toBe(1);
  });

  test("an error's Try again runs the tailoring again, and only then", async ({ page }) => {
    await open(page, "error");
    await expect(page.getByText("CV tailoring is unavailable right now, try again later")).toBeVisible();
    expect(await tailorRuns(page)).toBe(1);
    await page.getByRole("button", { name: "Try again" }).click();
    await expect.poll(() => tailorRuns(page)).toBe(2);
  });

  test("the job detail's Apply kit links here", async ({ page }) => {
    await page.goto(`/en/jobs?id=${JOB}`);
    const link = page.getByRole("link", { name: "Tailor my CV for this job" });
    // On a phone the Apply kit is an accordion section, closed until opened.
    if (!(await link.isVisible())) await page.getByText("Apply kit", { exact: true }).click();
    await link.click();
    await expect(page).toHaveURL((url) => url.pathname + url.search === `/en/tailor?id=${JOB}`);
  });
});
