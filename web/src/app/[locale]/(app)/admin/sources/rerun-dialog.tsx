"use client";

import type { ReactElement } from "react";

import { DIALOG_PRIMARY_BUTTON, DIALOG_SECONDARY_BUTTON } from "@/components/ui/button-classes";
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

import { sourceName } from "../admin-sources";
import type { RerunFlow } from "./use-rerun-flow";

/**
 * The confirm dialog of Re-run. No render shows it: it is the grant dialog's frame (480 px card, full screen on a
 * phone, title with the 44 px close button, one-sentence body, Cancel then the accent action, radius 12, 48 px high,
 * 15 px / 600) without the note field. A refusal or failure keeps it open with the grant dialog's error line. Focus
 * returns to the row's button.
 */
export function RerunDialog({
  locale,
  flow,
  cooldownHours,
}: {
  readonly locale: Locale;
  readonly flow: RerunFlow;
  readonly cooldownHours: number;
}): ReactElement | null {
  const { target } = flow;
  if (!target) return null;
  const name = sourceName(target.source);
  return (
    <DialogRoot
      open
      onOpenChange={(open) => {
        if (!open) flow.close();
      }}
    >
      <DialogContent
        maxWidth={480}
        onCloseAutoFocus={(event) => {
          event.preventDefault();
          target.trigger?.focus();
        }}
      >
        <DialogHeader>
          <DialogTitle className="min-w-0 [overflow-wrap:break-word]">
            {t(locale, "admin", "sources.dialog.title", { source: name })}
          </DialogTitle>
          <DialogCloseButton label={t(locale, "admin", "sources.dialog.close")} />
        </DialogHeader>
        <DialogDescription className="text-[14px]!">
          {cooldownHours > 0
            ? t(locale, "admin", "sources.dialog.body", { source: name, hours: cooldownHours })
            : t(locale, "admin", "sources.dialog.bodyNoWait", { source: name })}
        </DialogDescription>
        {flow.failure && (
          <p role="alert" className="m-0 text-[14px] leading-[1.6] text-danger">
            {flow.failure}
          </p>
        )}
        <DialogFooter>
          <DialogClose type="button" className={DIALOG_SECONDARY_BUTTON}>
            {t(locale, "admin", "sources.dialog.cancel")}
          </DialogClose>
          <button type="button" aria-disabled={flow.pending} onClick={flow.confirm} className={DIALOG_PRIMARY_BUTTON}>
            {t(locale, "admin", "sources.dialog.confirm")}
          </button>
        </DialogFooter>
      </DialogContent>
    </DialogRoot>
  );
}
