"use client";

import type { ReactElement } from "react";

import {
  DialogClose,
  DialogCloseButton,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogRoot,
  DialogTitle,
} from "@/components/ui/dialog";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

// DiscardDialog.dc.html: Cancel and Discard are 48 px, radius 12, padding 13/20, 15 / 600 (built at 48, so exact).
const BUTTON =
  "inline-flex min-h-12 cursor-pointer items-center justify-center rounded-xl border px-5 py-[13px] text-[15px] leading-5 font-semibold whitespace-nowrap focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent-text";

/**
 * The confirmation for dismissing a job (T080), built from `docs/design/pages/DiscardDialog.dc.html`: a 480 px card
 * (full screen on a phone, from WP03's dialog), the title with its close button, the question, Cancel and Discard.
 *
 * The render also lists eight discard reasons as a radio group ("Your answer tunes your ranking"). `PATCH
 * /v1/jobs/{id}/status` (api/openapi.yaml) takes only `status`, so there is nowhere to send a reason; the list is not
 * drawn, because a choice that is silently dropped would be a fake control. Reported as a backend gap in the checklist.
 *
 * Controlled by `open`/`onOpenChange` (Radix's dialog supports this without a `DialogTrigger`) so the card's
 * "Discard…" button and the detail view's status control drive the same component.
 */
export function JobDiscardDialog({
  open,
  onOpenChange,
  title,
  company,
  locale,
  onConfirm,
  onCloseAutoFocus,
}: {
  readonly open: boolean;
  readonly onOpenChange: (open: boolean) => void;
  readonly title: string;
  readonly company: string;
  readonly locale: Locale;
  readonly onConfirm: () => void;
  /** Where focus goes when the dialog closes. Without a `DialogTrigger` Radix has nothing to return it to. */
  readonly onCloseAutoFocus?: (event: Event) => void;
}): ReactElement {
  return (
    <DialogRoot open={open} onOpenChange={onOpenChange}>
      <DialogContent maxWidth={480} onCloseAutoFocus={onCloseAutoFocus}>
        <DialogHeader>
          <DialogTitle>{t(locale, "job", "discardDialog.title")}</DialogTitle>
          <DialogCloseButton label={t(locale, "job", "discardDialog.close")} />
        </DialogHeader>
        <DialogDescription className="text-[14px]!">
          {t(locale, "job", "discardDialog.body", { title, company })}
        </DialogDescription>
        <DialogFooter>
          <DialogClose className={`${BUTTON} border-border bg-surface text-text`}>
            {t(locale, "job", "discardDialog.cancel")}
          </DialogClose>
          <DialogClose onClick={onConfirm} className={`${BUTTON} border-accent bg-accent text-on-accent`}>
            {t(locale, "job", "discardDialog.confirm")}
          </DialogClose>
        </DialogFooter>
      </DialogContent>
    </DialogRoot>
  );
}
