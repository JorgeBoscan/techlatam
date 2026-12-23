"use client";

import { type ReactElement, type SyntheticEvent, useState } from "react";

import { DIALOG_DANGER_BUTTON, DIALOG_PRIMARY_BUTTON, DIALOG_SECONDARY_BUTTON } from "@/components/ui/button-classes";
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
import { Field } from "@/components/ui/field";
import { Textarea } from "@/components/ui/textarea";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import type { RowAction } from "./users-table";

/** What the dialog is for: Ban and Unban, or opening a user's profile for support (v1-61); not a table row action. */
export type ReasonAction = RowAction | "openProfile";

/** The dialog's strings per action (admin namespace keys). */
function copyOf(action: ReasonAction) {
  switch (action) {
    case "ban":
      return {
        title: "users.dialog.banTitle",
        body: "users.dialog.banBody",
        confirm: "users.dialog.confirmBan",
      } as const;
    case "unban":
      return {
        title: "users.dialog.unbanTitle",
        body: "users.dialog.unbanBody",
        confirm: "users.dialog.confirmUnban",
      } as const;
    case "openProfile":
      return {
        title: "users.dialog.openProfileTitle",
        body: "users.dialog.openProfileBody",
        confirm: "users.dialog.confirmOpenProfile",
      } as const;
  }
}

/** The API takes 1 to 500 characters after trimming (`AdminUserReason`). */
export const MAX_REASON_CHARS = 500;

function ReasonForm({
  locale,
  action,
  pending,
  error,
  onSubmit,
}: {
  readonly locale: Locale;
  readonly action: ReasonAction;
  readonly pending: boolean;
  readonly error: string | undefined;
  readonly onSubmit: (reason: string) => void;
}): ReactElement {
  const [reason, setReason] = useState("");
  const [missing, setMissing] = useState(false);

  function submit(event: SyntheticEvent<HTMLFormElement>): void {
    event.preventDefault();
    if (pending) return;
    if (reason.trim() === "") {
      setMissing(true);
      event.currentTarget.querySelector("textarea")?.focus();
      return;
    }
    onSubmit(reason.trim());
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-[18px]" noValidate>
      <Field
        label={t(locale, "admin", "users.dialog.reason")}
        description={t(locale, "admin", "users.dialog.reasonHint")}
        error={missing ? t(locale, "admin", "users.dialog.reasonRequired") : undefined}
        required
      >
        <Textarea
          rows={4}
          maxLength={MAX_REASON_CHARS}
          value={reason}
          onChange={(event) => {
            setReason(event.target.value);
            setMissing(false);
          }}
        />
      </Field>
      {error && (
        <p role="alert" className="m-0 text-[14px] leading-[1.6] text-danger">
          {error}
        </p>
      )}
      <DialogFooter>
        <DialogClose type="button" className={DIALOG_SECONDARY_BUTTON}>
          {t(locale, "admin", "users.dialog.cancel")}
        </DialogClose>
        <button
          type="submit"
          aria-disabled={pending}
          className={action === "ban" ? DIALOG_DANGER_BUTTON : DIALOG_PRIMARY_BUTTON}
        >
          {t(locale, "admin", copyOf(action).confirm)}
        </button>
      </DialogFooter>
    </form>
  );
}

/**
 * The reason dialog for Ban, Unban and Open profile. No render shows it, so it is the design system's own dialog (the discard
 * dialog's frame: 480 px card, full screen on a phone, title with the 44 px close button, Cancel then the action;
 * danger-filled for Ban, accent-filled for Unban and Open profile). The reason is required: an empty one shows an inline error and moves focus to the
 * field, nothing is sent. While a request is in flight the button is `aria-disabled`, never `disabled`, so the
 * keyboard never loses its place.
 *
 * Focus: it opens in the reason field, Tab cycles inside (Radix's trap), and on close it returns to `returnTo`, the
 * card button that opened it (Radix cannot know it: the dialog has no trigger of its own).
 */
export function ReasonDialog({
  locale,
  open,
  email,
  action,
  pending,
  error,
  onSubmit,
  onOpenChange,
  returnTo,
}: {
  readonly locale: Locale;
  readonly open: boolean;
  readonly email: string;
  readonly action: ReasonAction;
  readonly pending: boolean;
  readonly error: string | undefined;
  readonly onSubmit: (reason: string) => void;
  readonly onOpenChange: (open: boolean) => void;
  readonly returnTo: () => HTMLElement | null;
}): ReactElement {
  return (
    <DialogRoot open={open} onOpenChange={onOpenChange}>
      <DialogContent
        maxWidth={480}
        onOpenAutoFocus={(event) => {
          event.preventDefault();
          if (event.target instanceof HTMLElement) event.target.querySelector("textarea")?.focus();
        }}
        onCloseAutoFocus={(event) => {
          event.preventDefault();
          returnTo()?.focus();
        }}
      >
        <DialogHeader>
          <DialogTitle>{t(locale, "admin", copyOf(action).title)}</DialogTitle>
          <DialogCloseButton label={t(locale, "admin", "users.dialog.close")} />
        </DialogHeader>
        <DialogDescription className="text-[14px]!">
          {t(locale, "admin", copyOf(action).body, { email })}
        </DialogDescription>
        <ReasonForm locale={locale} action={action} pending={pending} error={error} onSubmit={onSubmit} />
      </DialogContent>
    </DialogRoot>
  );
}
