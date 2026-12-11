"use client";

import { Fragment, type ReactElement, type SyntheticEvent, useState } from "react";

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

import type { GrantAction } from "./use-grant-flow";

/** The API takes at most 200 characters of note (`AdminAIGrantRequest`); it is optional. */
export const MAX_NOTE_CHARS = 200;

/** The title with the email's break points after "@" and "." (`<wbr>`), so a long address wraps there, never mid-word. */
function titleWithEmail(title: string, email: string): ReactElement {
  const parts = title.split(email);
  if (parts.length !== 2) return <>{title}</>; // the email is not in the translated title exactly once: plain text
  const [before = "", after = ""] = parts;
  return (
    <>
      {before}
      {email.split(/(?<=[@.])/).map((part, index) => (
        <Fragment key={`${part}-${String(index)}`}>
          {index > 0 && <wbr />}
          {part}
        </Fragment>
      ))}
      {after}
    </>
  );
}

function NoteForm({
  locale,
  action,
  pending,
  error,
  onSubmit,
}: {
  readonly locale: Locale;
  readonly action: GrantAction;
  readonly pending: boolean;
  readonly error: string | undefined;
  readonly onSubmit: (note: string) => void;
}): ReactElement {
  const [note, setNote] = useState("");

  function submit(event: SyntheticEvent<HTMLFormElement>): void {
    event.preventDefault();
    if (!pending) onSubmit(note.trim());
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-[18px]" noValidate>
      <Field label={t(locale, "admin", "users.grant.note")} description={t(locale, "admin", "users.grant.noteHint")}>
        <Textarea
          rows={3}
          maxLength={MAX_NOTE_CHARS}
          value={note}
          onChange={(event) => {
            setNote(event.target.value);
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
          className={action === "grant" ? DIALOG_PRIMARY_BUTTON : DIALOG_DANGER_BUTTON}
        >
          {t(locale, "admin", action === "grant" ? "users.grant.confirm" : "users.grant.confirmRevoke")}
        </button>
      </DialogFooter>
    </form>
  );
}

/**
 * The Grant / Revoke AI access dialog. No render shows it, so it is the reason dialog's frame (480 px card, full screen
 * on a phone, title with the 44 px close button, Cancel then the action: accent-filled to grant, danger-filled to
 * revoke) with an optional note of up to 200 characters in place of the required reason. The note is saved in the
 * audit log. Focus opens in the note field and returns to `returnTo` (the card button that opened it).
 */
export function GrantDialog({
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
  readonly action: GrantAction;
  readonly pending: boolean;
  readonly error: string | undefined;
  readonly onSubmit: (note: string) => void;
  readonly onOpenChange: (open: boolean) => void;
  readonly returnTo: () => HTMLElement | null;
}): ReactElement {
  const granting = action === "grant";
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
          <DialogTitle className="min-w-0 [overflow-wrap:break-word]">
            {titleWithEmail(
              t(locale, "admin", granting ? "users.grant.title" : "users.grant.revokeTitle", { email }),
              email,
            )}
          </DialogTitle>
          <DialogCloseButton label={t(locale, "admin", "users.dialog.close")} />
        </DialogHeader>
        <DialogDescription className="text-[14px]!">
          {t(locale, "admin", granting ? "users.grant.body" : "users.grant.revokeBody")}
        </DialogDescription>
        <NoteForm locale={locale} action={action} pending={pending} error={error} onSubmit={onSubmit} />
      </DialogContent>
    </DialogRoot>
  );
}
