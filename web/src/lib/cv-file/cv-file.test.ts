import { strFromU8, unzipSync, unzlibSync } from "fflate";
import { describe, expect, it } from "vitest";

import { MOCK_TAILORED_CONTENT } from "@/lib/api-mock/fixtures/tailor";
import type { Contact } from "@/lib/contact-store";

import { buildDocx } from "./docx";
import type { CvLabels } from "./layout";
import { buildPdf } from "./pdf";

const labels: CvLabels = {
  summary: "Summary",
  experience: "Experience",
  education: "Education",
  certifications: "Certifications",
  duration: (months) => `${String(Math.round(months / 12))} years`,
};
// Invented values, never a real person's.
const contact: Contact = {
  name: "Zelda Quimby",
  email: "zelda@example.invalid",
  phone: "+000 555 0100",
  city: "Nowhere City",
  links: ["https://example.invalid/zelda"],
};
const BULLET = MOCK_TAILORED_CONTENT.roles?.[0]?.bullets?.[0] ?? "";

async function bytes(blob: Blob): Promise<Uint8Array> {
  return new Uint8Array(await blob.arrayBuffer());
}

/** One char per byte (TextDecoder's "latin1" is really windows-1252, which moves 0x80-0x9F). */
const latin1 = (data: Uint8Array): string => Array.from(data, (b) => String.fromCharCode(b)).join("");

async function docxText(blob: Blob): Promise<string> {
  const entry = unzipSync(await bytes(blob))["word/document.xml"];
  if (!entry) throw new Error("no document.xml");
  return strFromU8(entry);
}

/** Every text-show operand in the PDF's (deflated) content streams, hex strings decoded as Latin-1. */
async function pdfText(blob: Blob): Promise<string> {
  const raw = latin1(await bytes(blob));
  const out: string[] = [];
  for (const m of raw.matchAll(/stream\r?\n([\s\S]*?)\r?\nendstream/g)) {
    const body = m[1] ?? "";
    let text: string;
    try {
      text = latin1(unzlibSync(Uint8Array.from(body, (c) => c.charCodeAt(0))));
    } catch {
      continue;
    }
    for (const h of text.matchAll(/<([0-9A-Fa-f]+)>\s*Tj/g)) {
      out.push(String.fromCharCode(...((h[1] ?? "").match(/../g) ?? []).map((x) => parseInt(x, 16))));
    }
  }
  return out.join("\n");
}

describe("the DOCX built on the device", () => {
  it("holds the contact block first and the tailored content", async () => {
    const xml = await docxText(await buildDocx(MOCK_TAILORED_CONTENT, contact, labels));
    expect(xml).toContain("Zelda Quimby");
    expect(xml).toContain("zelda@example.invalid");
    expect(xml).toContain("https://example.invalid/zelda");
    expect(xml).toContain(BULLET);
    expect(xml.indexOf("Zelda Quimby")).toBeLessThan(xml.indexOf("Summary"));
  });

  it("has no contact block when the device kept none", async () => {
    const xml = await docxText(await buildDocx(MOCK_TAILORED_CONTENT, null, labels));
    expect(xml).toContain(BULLET);
    expect(xml).not.toContain("Zelda");
    expect(xml).not.toContain("example.invalid");
  });
});

describe("the PDF built on the device", () => {
  it("holds the contact block and the tailored content", async () => {
    const blob = await buildPdf(MOCK_TAILORED_CONTENT, contact, labels);
    expect(blob.type).toBe("application/pdf");
    const text = await pdfText(blob);
    expect(text).toContain("Zelda Quimby");
    expect(text).toContain("zelda@example.invalid");
    expect(text).toContain(BULLET);
  });

  it("has no contact block when the device kept none", async () => {
    const text = await pdfText(await buildPdf(MOCK_TAILORED_CONTENT, null, labels));
    expect(text).toContain(BULLET);
    expect(text).not.toContain("Zelda");
  });

  it("wraps long text and starts new pages instead of running off the page", async () => {
    const long = { ...MOCK_TAILORED_CONTENT, summary: "word ".repeat(2000), roles: [{ bullets: ["x".repeat(400)] }] };
    const raw = latin1(await bytes(await buildPdf(long, null, labels)));
    expect(raw.match(/\/Type\s*\/Page\b/g)?.length).toBeGreaterThan(1);
  });

  it("replaces characters the standard font cannot draw instead of failing", async () => {
    const odd = { ...MOCK_TAILORED_CONTENT, summary: "Arrow → done 🚀" };
    const text = await pdfText(await buildPdf(odd, null, labels));
    expect(text).toContain("Arrow ? done ?");
  });
});

describe("links from the device's contact block", () => {
  // The Privacy center accepts any parseable URL; a file must never turn one that is not http(s) into something clickable.
  const hostile: Contact = {
    name: "Zelda Quimby",
    links: ["javascript:alert(1)", "mailto:zelda@example.invalid", "data:text/html,x"],
  };

  it("never become a hyperlink in the DOCX, and show as plain text", async () => {
    const xml = await docxText(await buildDocx(MOCK_TAILORED_CONTENT, hostile, labels));
    expect(xml).not.toContain("w:hyperlink");
    expect(xml).toContain("javascript:alert(1)");
  });

  it("never become a link or an action in the PDF", async () => {
    const blob = await buildPdf(MOCK_TAILORED_CONTENT, hostile, labels);
    const raw = latin1(await bytes(blob));
    expect(raw).not.toMatch(/\/(Link|URI|JavaScript|Launch)\b/);
    expect(await pdfText(blob)).toContain("javascript:alert(1)");
  });
});
