import type { Contact } from "@/lib/contact-store";
import type { components } from "@/types/api";

export type CVContent = components["schemas"]["cv_content.v1"];

/** What the file says in each section heading, in the page's language; `duration` turns months into "4 years". */
export interface CvLabels {
  summary: string;
  experience: string;
  education: string;
  certifications: string;
  duration: (months: number) => string;
}

/** One line of the file, in reading order. Both formats draw the same blocks, so they never drift apart. */
export interface CvBlock {
  kind: "name" | "contact" | "heading" | "text" | "role" | "bullet";
  text: string;
}

const block = (kind: CvBlock["kind"], text: string): CvBlock => ({ kind, text });

const join = (parts: (string | number | undefined)[]): string =>
  parts.filter((p) => p !== undefined && p !== "").join(" · ");

function contactBlocks(contact: Contact | null | undefined): CvBlock[] {
  if (!contact) return [];
  const name = contact.name?.trim();
  const line = join([contact.email, contact.phone, contact.city].map((v) => v?.trim()));
  return [
    ...(name ? [block("name", name)] : []),
    ...(line ? [block("contact", line)] : []),
    ...(contact.links ?? []).map((link) => block("contact", link)),
  ];
}

function roleBlocks(content: CVContent, labels: CvLabels): CvBlock[] {
  const roles = content.roles ?? [];
  if (roles.length === 0) return [];
  return [
    block("heading", labels.experience),
    ...roles.flatMap((role): CvBlock[] => [
      block(
        "role",
        join([role.title, role.company, role.duration_months ? labels.duration(role.duration_months) : undefined]),
      ),
      ...(role.bullets ?? []).map((text) => block("bullet", text)),
    ]),
  ];
}

/** The contact block comes first and only when the device has one; the rest is the tailored content. */
export function layoutCv(content: CVContent, contact: Contact | null | undefined, labels: CvLabels): CvBlock[] {
  const education = content.education ?? [];
  const certifications = content.certifications ?? [];
  return [
    ...contactBlocks(contact),
    ...(content.summary ? [block("heading", labels.summary), block("text", content.summary)] : []),
    ...roleBlocks(content, labels),
    ...(education.length > 0
      ? [block("heading", labels.education), ...education.map((e) => block("text", join([e.degree, e.field, e.year])))]
      : []),
    ...(certifications.length > 0
      ? [block("heading", labels.certifications), ...certifications.map((c) => block("text", join([c.name, c.year])))]
      : []),
  ];
}
