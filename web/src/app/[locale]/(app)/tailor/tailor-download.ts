import { contactStore } from "@/lib/contact-store";
import { buildDocx } from "@/lib/cv-file/docx";
import type { CVContent, CvLabels } from "@/lib/cv-file/layout";
import { buildPdf } from "@/lib/cv-file/pdf";

export type FileKind = "docx" | "pdf";

/** The browser saves a Blob through an object URL and a link, so nothing is sent anywhere. */
function save(blob: Blob, name: string): void {
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url;
  link.download = name;
  document.body.append(link);
  link.click();
  link.remove();
  // The click has started the save by now; the URL is only a handle to the Blob in this tab's memory.
  setTimeout(() => {
    URL.revokeObjectURL(url);
  }, 0);
}

/**
 * Builds the file on this device from the tailored content and the contact block kept here, then saves it. The contact
 * block is read from the encrypted on-device store and goes into the file only: no request is made.
 */
export async function downloadCv(kind: FileKind, content: CVContent, labels: CvLabels, name: string): Promise<void> {
  const contact = (await contactStore().load()) ?? null;
  const blob = kind === "docx" ? await buildDocx(content, contact, labels) : await buildPdf(content, contact, labels);
  save(blob, name);
}
