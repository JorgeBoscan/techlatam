import type { IRunOptions } from "docx";

import type { Contact } from "@/lib/contact-store";

import type { CVContent, CvLabels } from "./layout";
import { layoutCv } from "./layout";

const BOLD: IRunOptions = { bold: true };

/** A DOCX made in the browser from the tailored content and the contact block kept on the device. */
export async function buildDocx(content: CVContent, contact: Contact | null, labels: CvLabels): Promise<Blob> {
  // Loaded only when a person downloads, so the page's first load never carries it.
  const { Document, HeadingLevel, Packer, Paragraph, TextRun } = await import("docx");
  const children = layoutCv(content, contact, labels).map(({ kind, text }) => {
    const run = (strong: boolean) => new TextRun({ ...(strong ? BOLD : {}), text });
    if (kind === "name") return new Paragraph({ heading: HeadingLevel.TITLE, children: [run(true)] });
    if (kind === "heading") return new Paragraph({ heading: HeadingLevel.HEADING_2, children: [run(false)] });
    if (kind === "bullet") return new Paragraph({ bullet: { level: 0 }, children: [run(false)] });
    return new Paragraph({ children: [run(kind === "role")] });
  });
  return Packer.toBlob(new Document({ sections: [{ children }] }));
}
