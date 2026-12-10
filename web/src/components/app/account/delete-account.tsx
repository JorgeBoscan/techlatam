"use client";

import type { ReactElement } from "react";
import { useState } from "react";

import {
  DIALOG_DANGER_BUTTON,
  DIALOG_DANGER_OUTLINE_BUTTON,
  DIALOG_SECONDARY_BUTTON,
} from "@/components/ui/button-classes";
import {
  DialogClose,
  DialogCloseButton,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogRoot,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { ApiError } from "@/lib/api-client";
import { endHostedSession } from "@/lib/auth/after-logout";
import { useDeleteAccount } from "@/lib/queries/me";

interface DeleteDialogBodyProps {
  readonly locale: Locale;
  readonly confirmText: string;
  readonly onConfirmText: (value: string) => void;
  readonly pending: boolean;
  readonly error: Error | null;
  readonly ready: boolean;
  readonly onConfirm: () => void;
}

/** The refusal reasons the API names; anything else gets the generic message. */
function errorBodyText(locale: Locale, error: Error): string {
  const code = error instanceof ApiError ? error.code : "";
  if (code === "admin_cannot_delete") return t(locale, "settings", "settings.delete.dialog.errorAdminBody");
  if (code === "deletion_incomplete") return t(locale, "settings", "settings.delete.dialog.errorIncompleteBody");
  return t(locale, "settings", "settings.delete.dialog.errorBody");
}

/** The heading is "not deleted" except when the data is gone and only the sign-out is unfinished. */
function errorHeadingText(locale: Locale, error: Error): string {
  const incomplete = error instanceof ApiError && error.code === "deletion_incomplete";
  const key = incomplete ? "settings.delete.dialog.errorIncompleteHeading" : "settings.delete.dialog.errorHeading";
  return t(locale, "settings", key);
}

/** The dialog's content: title row, sentence, the typed confirmation, the error and the two buttons. */
function DeleteDialogBody({
  locale,
  confirmText,
  onConfirmText,
  pending,
  error,
  ready,
  onConfirm,
}: DeleteDialogBodyProps): ReactElement {
  const confirmWord = t(locale, "settings", "settings.delete.dialog.confirmWord");
  return (
    <>
      <DialogHeader>
        <DialogTitle>{t(locale, "settings", "settings.delete.dialog.title")}</DialogTitle>
        <DialogCloseButton label={t(locale, "ui", "dialog.close")} />
      </DialogHeader>
      <DialogDescription>{t(locale, "settings", "settings.delete.dialog.body")}</DialogDescription>
      <Field
        label={t(locale, "settings", "settings.delete.dialog.confirmLabel")}
        description={t(locale, "settings", "settings.delete.dialog.confirmHint")}
      >
        <Input
          value={confirmText}
          onChange={(event) => {
            if (!pending) onConfirmText(event.target.value);
          }}
          placeholder={confirmWord}
          autoComplete="off"
          aria-disabled={pending || undefined}
          readOnly={pending}
        />
      </Field>
      {error && (
        <div role="alert" className="rounded-[10px] border border-danger bg-danger-soft p-3 text-sm text-danger">
          <p className="m-0 font-semibold">{errorHeadingText(locale, error)}</p>
          <p className="m-0">{errorBodyText(locale, error)}</p>
        </div>
      )}
      <DialogFooter>
        <DialogClose
          aria-disabled={pending || undefined}
          onClick={(event) => {
            if (pending) event.preventDefault();
          }}
          className={DIALOG_SECONDARY_BUTTON}
        >
          {t(locale, "settings", "settings.delete.dialog.cancelButton")}
        </DialogClose>
        <button
          type="button"
          data-testid="delete-account-confirm"
          aria-disabled={!ready || pending}
          onClick={onConfirm}
          className={DIALOG_DANGER_BUTTON}
        >
          {pending
            ? t(locale, "settings", "settings.delete.dialog.deletingButton")
            : t(locale, "settings", "settings.delete.dialog.confirmButton")}
        </button>
      </DialogFooter>
    </>
  );
}

/**
 * Delete my account (T096, F1 + F21). Irreversible, so it is behind an
 * explicit, deliberate gesture rather than a single click: neither
 * `Settings.dc.html` nor `Privacy.dc.html` specifies the confirmation
 * gesture (both show a bare button with no dialog), so this WP picks
 * one and records the choice (handover note / DECISIONS.md) — a typed
 * "DELETE" confirmation inside WP05's dialog, the same pattern used
 * elsewhere for irreversible actions, never a browser-level `confirm()`
 * (forbidden in this environment, and unstyleable/untranslatable
 * besides). The dialog takes the design system's look: the 480 px panel
 * (full screen on a phone), the 44 px close button, 48 px buttons.
 *
 * Why a hard navigation, not a React state swap, on success: confirming
 * calls WP06's `useDeleteAccount`, whose own `onSuccess` clears the
 * entire query cache. That immediately makes the shared `SessionProvider`
 * (which every signed-in page sits under, including this one) refetch
 * `GET /v1/me`, get a 401 "account_deleted", and have `AppShell`'s
 * `SignedInGate` redirect to sign-in — a race this component cannot win
 * by rendering a farewell message inside the same tree, because that
 * tree is what `SignedInGate` is about to blank out. `window.location.href`
 * is set in this mutation's own `onSuccess` callback, which TanStack Query
 * runs synchronously, in the same tick, before React ever commits the
 * re-render the cleared cache triggers — so the navigation to
 * `/{locale}/account-deleted` (a plain page outside both the `(app)` and
 * `(public)` route groups, so it never queries the API at all — T096's
 * edge case: "the post-deletion state must not attempt any authenticated
 * request") starts before `SignedInGate` ever gets a chance to redirect
 * anywhere else.
 *
 * Closing is refused while the request is in flight (Escape, the close button, Cancel): resetting the mutation
 * would drop the `onSuccess` navigation above for an account that is already gone.
 */
export function DeleteAccount({ locale }: { readonly locale: Locale }): ReactElement {
  const [open, setOpen] = useState(false);
  const [confirmText, setConfirmText] = useState("");
  const confirmWord = t(locale, "settings", "settings.delete.dialog.confirmWord");
  const mutation = useDeleteAccount();
  const pending = mutation.isPending;
  const ready = confirmText === confirmWord;

  function handleOpenChange(next: boolean): void {
    if (!next && pending) return;
    setOpen(next);
    if (!next) {
      setConfirmText("");
      mutation.reset();
    }
  }

  function handleConfirm(): void {
    if (!ready || pending) return;
    mutation.mutate(undefined, {
      onSuccess: () => {
        endHostedSession(locale, "account-deleted");
      },
    });
  }

  return (
    <DialogRoot open={open} onOpenChange={handleOpenChange}>
      <DialogTrigger data-testid="delete-account-trigger" className={DIALOG_DANGER_OUTLINE_BUTTON}>
        {t(locale, "settings", "settings.delete.button")}
      </DialogTrigger>
      <DialogContent
        maxWidth={480}
        dismissible={!pending}
        onOpenAutoFocus={(event) => {
          // The one thing to do here is type the word: focus goes to the field, not to the close button.
          event.preventDefault();
          if (event.target instanceof HTMLElement) event.target.querySelector("input")?.focus();
        }}
      >
        <DeleteDialogBody
          locale={locale}
          confirmText={confirmText}
          onConfirmText={setConfirmText}
          pending={pending}
          error={mutation.error}
          ready={ready}
          onConfirm={handleConfirm}
        />
      </DialogContent>
    </DialogRoot>
  );
}
