"use client";

import type { ReactElement } from "react";
import { useEffect, useState } from "react";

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

import { DISCARD_REASONS, type DiscardReason } from "./discard-reasons";

// DiscardDialog.dc.html: Cancel and Discard are 48 px, radius 12, padding 13/20, 15 / 600 (built at 48, so exact).
export const DIALOG_BUTTON =
  "inline-flex min-h-12 cursor-pointer items-center justify-center rounded-xl border px-5 py-[13px] text-[15px] leading-5 font-semibold whitespace-nowrap focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent-text";

/**
 * The confirmation for dismissing a job (T080), built from `docs/design/pages/DiscardDialog.dc.html`: a 480 px card
 * (full screen on a phone, from WP03's dialog), the title with its close button, the question, the eight reasons as a
 * radio group (none pre-selected; the answer is optional and goes to `PATCH /v1/jobs/{id}/status` as `reason`), Cancel
 * and Discard.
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
  readonly onConfirm: (reason?: DiscardReason) => void;
  /** Where focus goes when the dialog closes. Without a `DialogTrigger` Radix has nothing to return it to. */
  readonly onCloseAutoFocus?: (event: Event) => void;
}): ReactElement {
  const [reason, setReason] = useState<DiscardReason | undefined>(undefined);
  useEffect(() => {
    if (open) setReason(undefined);
  }, [open]);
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
        <fieldset className="m-0 border-none p-0">
          <legend className="sr-only">{t(locale, "job", "discardDialog.reasonLegend")}</legend>
          {DISCARD_REASONS.map((key) => (
            <label key={key} className="flex min-h-9 cursor-pointer items-center gap-2 text-sm text-text">
              <input
                type="radio"
                name="discard-reason"
                value={key}
                checked={reason === key}
                onChange={() => {
                  setReason(key);
                }}
                className="m-0 size-[18px] flex-none cursor-pointer accent-accent"
              />
              {t(locale, "job", `discardReason.${key}`)}
            </label>
          ))}
        </fieldset>
        <DialogFooter>
          <DialogClose className={`${DIALOG_BUTTON} border-border bg-surface text-text`}>
            {t(locale, "job", "discardDialog.cancel")}
          </DialogClose>
          <DialogClose
            onClick={() => {
              onConfirm(reason);
            }}
            className={`${DIALOG_BUTTON} border-accent bg-accent text-on-accent`}
          >
            {t(locale, "job", "discardDialog.confirm")}
          </DialogClose>
        </DialogFooter>
      </DialogContent>
    </DialogRoot>
  );
}
