"use client";

import type { ReactElement } from "react";

import { DialogClose, DialogContent, DialogDescription, DialogRoot, DialogTitle } from "@/components/ui/dialog";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

/**
 * The confirmation for dismissing a job (T080), built from
 * `docs/design/pages/DiscardDialog.dc.html`. The design also offers a
 * discard-reason radio group, but `PATCH /v1/jobs/{id}/status`
 * (api/openapi.yaml) takes only `status` — there is no field to carry a
 * reason — so that part of the design has no contract to land on and is
 * left out here rather than captured and silently dropped; recorded as a
 * design-vs-contract divergence in `docs/DECISIONS.md` for the
 * maintainer.
 *
 * Controlled by `open`/`onOpenChange` (Radix's dialog primitive supports
 * this without a `DialogTrigger`) so both the card's "Discard…" button
 * and the detail view's status control can drive the same component.
 */
export function JobDiscardDialog({
  open,
  onOpenChange,
  title,
  company,
  locale,
  onConfirm,
}: {
  readonly open: boolean;
  readonly onOpenChange: (open: boolean) => void;
  readonly title: string;
  readonly company: string;
  readonly locale: Locale;
  readonly onConfirm: () => void;
}): ReactElement {
  return (
    <DialogRoot open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogTitle className="font-display text-xl font-bold">{t(locale, "job", "discardDialog.title")}</DialogTitle>
        <DialogDescription className="text-sm text-muted">
          {t(locale, "job", "discardDialog.body", { title, company })}
        </DialogDescription>
        <div className="mt-4 flex justify-end gap-3">
          <DialogClose className="min-h-11 rounded-[12px] border border-border bg-surface px-5 text-sm font-semibold text-text">
            {t(locale, "job", "discardDialog.cancel")}
          </DialogClose>
          <DialogClose
            onClick={onConfirm}
            className="min-h-11 rounded-[12px] border border-accent bg-accent px-5 text-sm font-semibold text-inverse-text"
          >
            {t(locale, "job", "discardDialog.confirm")}
          </DialogClose>
        </div>
      </DialogContent>
    </DialogRoot>
  );
}
