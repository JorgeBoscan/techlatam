import { type Download, expect, type Page, test } from "@playwright/test";
import { strFromU8, unzipSync, unzlibSync } from "fflate";

// FR-010, SC-002: the contact details kept on the device go into the downloaded file and nowhere else. A person's CV
// is read once (the AI run puts the contact details in the encrypted on-device store), then the tailoring is run,
// regenerated and downloaded as DOCX and PDF, and nothing the page sent after that carries any of the values.
const JOB = "00000000-0000-4000-8000-000000000005";
// The stand-in CV read answers with these (api-mock/ai-run.ts, MOCK_AI_RUN_CONTACT).
const MARKERS = ["Ana Pérez", "ana.perez@example.test", "+52 55 0000 0000", "Mexico City", "https://example.test/ana"];
// What a request could carry them as: as written, URL-encoded, with the spaces as `+`, and as the e-mail's local part.
const FORMS = [...MARKERS, ...MARKERS.map(encodeURIComponent), ...MARKERS.map((m) => m.replaceAll(" ", "+"))];

const CV = { name: "cv.pdf", mimeType: "application/pdf", buffer: Buffer.from("%PDF-1.4 stand-in") };

/** Runs in the page: whether the encrypted contact record is in the device's store yet. */
const contactStored = (): Promise<boolean> =>
  new Promise((resolve) => {
    const open = indexedDB.open("tl-contact", 1);
    open.onerror = () => {
      resolve(false);
    };
    open.onsuccess = () => {
      const keys = open.result.transaction("kv", "readonly").objectStore("kv").getAllKeys();
      keys.onsuccess = () => {
        open.result.close();
        resolve(keys.result.map(String).includes("contact"));
      };
    };
  });

async function saveContactOnDevice(page: Page): Promise<void> {
  await page.goto("/en/ai-run");
  await page.getByLabel("Choose a file or drop it here").setInputFiles(CV);
  await expect(page.getByTestId("ai-run-file-name")).toHaveText("cv.pdf");
  await page.getByRole("button", { name: "Run this month's AI ranking" }).click();
  // The CV is read before the run starts, so once the run is done the contact is stored (reading the database earlier
  // would create it empty at version 1 and the store could never open it).
  await expect(page.getByText("You've used this month's AI run")).toBeVisible({ timeout: 20_000 });
  await expect.poll(() => page.evaluate(contactStored), { timeout: 20_000 }).toBe(true);
}

async function readDownload(download: Download): Promise<Buffer> {
  const chunks: Buffer[] = [];
  for await (const chunk of (await download.createReadStream()) as AsyncIterable<Buffer>) chunks.push(chunk);
  return Buffer.concat(chunks);
}

function text(bytes: Buffer, kind: "docx" | "pdf"): string {
  if (kind === "docx") {
    const entry = Object.entries(unzipSync(new Uint8Array(bytes))).find(([name]) => name === "word/document.xml");
    return strFromU8(entry?.[1] ?? new Uint8Array());
  }
  const latin1 = (data: Uint8Array): string => Array.from(data, (b) => String.fromCharCode(b)).join("");
  const out: string[] = [];
  for (const m of latin1(new Uint8Array(bytes)).matchAll(/stream\r?\n([\s\S]*?)\r?\nendstream/g)) {
    try {
      const stream = latin1(unzlibSync(Uint8Array.from(m[1] ?? "", (c) => c.charCodeAt(0))));
      for (const h of stream.matchAll(/<([0-9A-Fa-f]+)>\s*Tj/g)) {
        out.push(String.fromCharCode(...((h[1] ?? "").match(/../g) ?? []).map((x) => parseInt(x, 16))));
      }
    } catch {
      // Not a deflated stream (an image, a font): nothing to read.
    }
  }
  return out.join("\n");
}

test("no contact value reaches the server while tailoring and downloading; the files hold them", async ({ page }) => {
  test.setTimeout(60_000);
  await page.addInitScript(() => {
    window.localStorage.setItem("tl.e2eAiRun", "available");
    window.localStorage.setItem("tl.e2eTailor", "ok");
  });
  await saveContactOnDevice(page);

  // From here on, every request the browser makes is recorded: URL, headers and body.
  const seen: string[] = [];
  page.on("request", (request) => {
    seen.push(`${request.method()} ${request.url()} ${JSON.stringify(request.headers())} ${request.postData() ?? ""}`);
  });
  // The stand-in's log lives as long as the page: this navigation starts it empty, after the contact was saved.
  await page.goto(`/en/tailor?id=${JOB}`);
  await expect(page.getByText("Made by AI")).toBeVisible();
  await page.getByRole("button", { name: "Regenerate" }).click();
  await expect(page.getByText("1 of 3 tailorings left this month", { exact: false })).toBeVisible();

  // Building a file is on-device work: from here the downloads make no API request at all.
  const logged = (): Promise<number> => page.evaluate(() => (window.__tlMockRequests ?? []).length);
  const apiBefore = await logged();
  const seenBefore = seen.length;

  const files = new Map<"docx" | "pdf", Buffer>();
  for (const [button, kind] of [
    ["Download DOCX", "docx"],
    ["Download PDF", "pdf"],
  ] as const) {
    const download = page.waitForEvent("download");
    await page.getByRole("button", { name: button }).click();
    files.set(kind, await readDownload(await download));
  }

  expect(await logged(), "a download called the API").toBe(apiBefore);
  const during = seen.slice(seenBefore).map((r) => r.split(" ")[1] ?? "");
  // Only the page's own code (the file builders load as static chunks) may be fetched; nothing else, nowhere else.
  for (const url of during.filter((u) => /^https?:/.test(u))) {
    expect(new URL(url).pathname, `a download requested ${url}`).toMatch(/^\/_next\/static\//);
  }

  // The stand-in's own record of every API request since this page loaded, after the contact was saved: path, params and body.
  const api = await page.evaluate(() => (window.__tlMockRequests ?? []).map((r) => JSON.stringify(r)));
  // The test must not pass for lack of evidence: the tailoring ran twice and both were recorded.
  expect(api.filter((r) => r.includes('"/v1/tailor/{job_id}"'))).toHaveLength(2);
  expect(seen.length).toBeGreaterThan(0);
  for (const sent of [...api, ...seen]) {
    for (const form of FORMS) expect(sent, `a request carries "${form}"`).not.toContain(form);
  }

  // The files are where the contact details went.
  for (const kind of ["docx", "pdf"] as const) {
    const content = text(files.get(kind) ?? Buffer.alloc(0), kind);
    expect(content).toContain("Ana");
    expect(content).toContain("ana.perez@example.test");
    expect(content).toContain("Built a Go ledger service for 2M daily transactions.");
  }
});
