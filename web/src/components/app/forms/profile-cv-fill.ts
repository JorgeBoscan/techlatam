import { type Contact, contactStore } from "@/lib/contact-store";

import type { Profile } from "./profile-document";
import type { CvFill } from "./use-onboarding-cv";

/**
 * The profile the form save starts from. A read that saved nothing leaves the CV-part fields the form has no control
 * for (leadership and domains) only in the read's answer, so they join the stored profile here and go out with the
 * form's own fields. No read, no change.
 */
export function withCvFill(existing: Profile | undefined, fill: CvFill | undefined): Profile | undefined {
  if (fill === undefined) return existing;
  const { leadership, domains } = fill.part;
  return {
    ...(existing ?? fill.part), // the form's own fields are replaced by the save; nothing else of a read's part is kept
    ...(leadership !== undefined && { leadership }),
    ...(domains !== undefined && { domains }),
  };
}

/**
 * Keeps the contact details of a read on this device (encrypted, ARCHITECTURE §14.4) once the profile is saved, and
 * never before. A store that is not available (a private window) only means they are not kept: the save went through.
 */
export async function keepContact(contact: Contact): Promise<void> {
  try {
    await contactStore().save(contact);
  } catch {
    // IndexedDB blocked: the contact is simply not kept on this device.
  }
}

/**
 * What follows a successful form save: the contact details of a CV read are kept on this device now, and never before
 * (the save may fail, or the person may leave), then the page carries on to `next`.
 */
export function finishSave(fill: CvFill | undefined, router: { push: (href: string) => void }, next: string): void {
  if (fill === undefined) router.push(next);
  else
    void keepContact(fill.contact).then(() => {
      router.push(next);
    });
}
