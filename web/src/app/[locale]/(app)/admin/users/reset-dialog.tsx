"use client";

import { type ReactElement, type SyntheticEvent, useState } from "react";

import { DIALOG_DANGER_BUTTON, DIALOG_SECONDARY_BUTTON } from "@/components/ui/button-classes";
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
import { Input } from "@/components/ui/input";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

function ConfirmForm({
  locale,
  email,
  pending,
  error,
  onSubmit,
}: {
  readonly locale: Locale;
  readonly email: string;
  readonly pending: boolean;
  readonly error: string | undefined;
  readonly onSubmit: () => void;
}): ReactElement {
  const [typed, setTyped] = useState("");
  // Exact, case-sensitive, untrimmed: the account's email as the list shows it.
  const matches = typed === email;

  function submit(event: SyntheticEvent<HTMLFormElement>): void {
    event.preventDefault();
    if (pending || !matches) return;
    onSubmit();
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-[18px]" noValidate>
      <Field label={t(locale, "admin", "users.resetDialog.confirmLabel")}>
        <Input
          type="text"
          autoComplete="off"
          autoCapitalize="none"
          spellCheck={false}
          value={typed}
          onChange={(event) => {
            setTyped(event.target.value);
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
          disabled={!matches}
          aria-disabled={pending}
          aria-busy={pending}
          className={`${DIALOG_DANGER_BUTTON} disabled:cursor-not-allowed disabled:opacity-60`}
        >
          {t(locale, "admin", "users.resetDialog.confirm")}
        </button>
      </DialogFooter>
    </form>
  );
}

/**
 * The confirmation dialog for Reset account. No render shows it, so it is the reason dialog's frame (480 px card,
 * full screen on a phone, title with the 44 px close button, Cancel then the danger button) with the email field in
 * place of the reason: the danger button stays disabled until the field holds the account's email exactly.
 *
 * Focus: it opens in the email field, Tab cycles inside (Radix's trap), and on close it returns to `returnTo`, the card
 * button that opened it. While a request is in flight the button is `aria-busy` and `aria-disabled`, so the keyboard
 * never loses its place.
 */
export function ResetDialog({
  locale,
  open,
  email,
  pending,
  error,
  onSubmit,
  onOpenChange,
  returnTo,
}: {
  readonly locale: Locale;
  readonly open: boolean;
  readonly email: string;
  readonly pending: boolean;
  readonly error: string | undefined;
  readonly onSubmit: () => void;
  readonly onOpenChange: (open: boolean) => void;
  readonly returnTo: () => HTMLElement | null;
}): ReactElement {
  return (
    <DialogRoot open={open} onOpenChange={onOpenChange}>
      <DialogContent
        maxWidth={480}
        onOpenAutoFocus={(event) => {
          event.preventDefault();
          if (event.target instanceof HTMLElement) event.target.querySelector("input")?.focus();
        }}
        onCloseAutoFocus={(event) => {
          event.preventDefault();
          returnTo()?.focus();
        }}
      >
        <DialogHeader>
          <DialogTitle className="min-w-0 [overflow-wrap:anywhere]">
            {t(locale, "admin", "users.resetDialog.title", { email })}
          </DialogTitle>
          <DialogCloseButton label={t(locale, "admin", "users.dialog.close")} />
        </DialogHeader>
        <DialogDescription asChild>
          <div className="flex flex-col gap-3 text-[14px]!">
            <p className="m-0">
              <strong className="text-text">{t(locale, "admin", "users.resetDialog.deleted")}</strong>{" "}
              {t(locale, "admin", "users.resetDialog.deletedList")}
            </p>
            <p className="m-0">
              <strong className="text-text">{t(locale, "admin", "users.resetDialog.kept")}</strong>{" "}
              {t(locale, "admin", "users.resetDialog.keptList")}
            </p>
          </div>
        </DialogDescription>
        <ConfirmForm locale={locale} email={email} pending={pending} error={error} onSubmit={onSubmit} />
      </DialogContent>
    </DialogRoot>
  );
}
