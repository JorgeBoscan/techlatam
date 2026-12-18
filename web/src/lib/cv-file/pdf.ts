import type { Contact } from "@/lib/contact-store";

import type { CvBlock, CVContent, CvLabels } from "./layout";
import { layoutCv } from "./layout";

const PAGE = { width: 595, height: 842, margin: 56 } as const;
const STYLE: Record<CvBlock["kind"], { size: number; bold: boolean; indent: number; gap: number }> = {
  name: { size: 20, bold: true, indent: 0, gap: 4 },
  contact: { size: 10, bold: false, indent: 0, gap: 0 },
  heading: { size: 13, bold: true, indent: 0, gap: 12 },
  text: { size: 10.5, bold: false, indent: 0, gap: 2 },
  role: { size: 11, bold: true, indent: 0, gap: 6 },
  bullet: { size: 10.5, bold: false, indent: 14, gap: 1 },
};

interface Measure {
  widthOfTextAtSize(text: string, size: number): number;
}

/** Greedy line wrap by measured width; a single word wider than the line is cut where it overflows. */
function wrap(text: string, font: Measure, size: number, width: number): string[] {
  const lines: string[] = [];
  let line = "";
  for (const word of text.split(/\s+/).filter(Boolean)) {
    const next = line ? `${line} ${word}` : word;
    if (font.widthOfTextAtSize(next, size) <= width) {
      line = next;
      continue;
    }
    if (line) lines.push(line);
    let rest = word;
    while (font.widthOfTextAtSize(rest, size) > width && rest.length > 1) {
      let cut = rest.length - 1;
      while (cut > 1 && font.widthOfTextAtSize(rest.slice(0, cut), size) > width) cut -= 1;
      lines.push(rest.slice(0, cut));
      rest = rest.slice(cut);
    }
    line = rest;
  }
  if (line) lines.push(line);
  return lines;
}

/** A PDF made in the browser: a standard font, wrapped lines, new pages as needed. */
export async function buildPdf(content: CVContent, contact: Contact | null, labels: CvLabels): Promise<Blob> {
  // Loaded only when a person downloads, so the page's first load never carries it.
  const { PDFDocument, StandardFonts } = await import("@pdfme/pdf-lib");
  const pdf = await PDFDocument.create();
  const regular = await pdf.embedFont(StandardFonts.Helvetica);
  const bold = await pdf.embedFont(StandardFonts.HelveticaBold);
  // A standard font draws only its own character set: anything else (an arrow, an emoji) becomes "?".
  const supported = new Set(regular.getCharacterSet());
  const safe = (text: string) => Array.from(text, (ch) => (supported.has(ch.codePointAt(0) ?? 0) ? ch : "?")).join("");

  let page = pdf.addPage([PAGE.width, PAGE.height]);
  let y = PAGE.height - PAGE.margin;
  for (const block of layoutCv(content, contact, labels)) {
    const style = STYLE[block.kind];
    const font = style.bold ? bold : regular;
    const text = safe(block.kind === "bullet" ? `• ${block.text}` : block.text);
    y -= style.gap;
    for (const line of wrap(text, font, style.size, PAGE.width - 2 * PAGE.margin - style.indent)) {
      y -= style.size * 1.3;
      if (y < PAGE.margin) {
        page = pdf.addPage([PAGE.width, PAGE.height]);
        y = PAGE.height - PAGE.margin - style.size * 1.3;
      }
      page.drawText(line, { x: PAGE.margin + style.indent, y, size: style.size, font });
    }
  }
  return new Blob([new Uint8Array(await pdf.save({ useObjectStreams: false }))], { type: "application/pdf" });
}
