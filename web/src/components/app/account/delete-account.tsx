"use client";

import type { ReactElement } from "react";
import { useId, useState } from "react";

import {
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogRoot,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { t } from "@/i18n/dictionaries";
import { type Locale, localePath } from "@/i18n/locales";
import { useDeleteAccount } from "@/lib/queries/me";

/**
 * Delete my account (T096, F1 + F21). Irreversible, so it is behind an
 * explicit, deliberate gesture rather than a single click: neither
 * `Settings.dc.html` nor `Privacy.dc.html` specifies the confirmation
 * gesture (both show a bare button with no dialog), so this WP picks
 * one and records the choice (handover note / DECISIONS.md) — a typed
 * "DELETE" confirmation inside WP05's dialog, the same pattern used
 * elsewhere for irreversible actions, never a browser-level `confirm()`
 * (forbidden in this environment, and unstyleable/untranslatable
 * besides).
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
 */
export function DeleteAccount({ locale }: { readonly locale: Locale }): ReactElement {
  const [open, setOpen] = useState(false);
  const [confirmText, setConfirmText] = useState("");
  const confirmInputId = useId();
  const confirmWord = t(locale, "settings", "settings.delete.dialog.confirmWord");
  const mutation = useDeleteAccount();

  function handleOpenChange(next: boolean): void {
    setOpen(next);
    if (!next) {
      setConfirmText("");
      mutation.reset();
    }
  }

  function handleConfirm(): void {
    mutation.mutate(undefined, {
      onSuccess: () => {
        window.location.href = `${localePath(locale)}/account-deleted`;
      },
    });
  }

  return (
    <DialogRoot open={open} onOpenChange={handleOpenChange}>
      <DialogTrigger
        data-testid="delete-account-trigger"
        className="inline-flex min-h-11 items-center justify-center rounded-[8px] border border-danger bg-surface px-4 text-sm font-semibold text-danger"
      >
        {t(locale, "settings", "settings.delete.button")}
      </DialogTrigger>
      <DialogContent dismissible={!mutation.isPending}>
        <DialogTitle className="font-display text-lg font-bold text-text">
          {t(locale, "settings", "settings.delete.dialog.title")}
        </DialogTitle>
        <DialogDescription className="text-sm text-muted">
          {t(locale, "settings", "settings.delete.dialog.body")}
        </DialogDescription>
        <div className="mt-4 flex flex-col gap-2">
          <label htmlFor={confirmInputId} className="text-sm font-medium text-text">
            {t(locale, "settings", "settings.delete.dialog.confirmLabel")}
          </label>
          <Input
            id={confirmInputId}
            value={confirmText}
            onChange={(event) => {
              setConfirmText(event.target.value);
            }}
            placeholder={confirmWord}
            autoComplete="off"
            disabled={mutation.isPending}
          />
          <p className="text-sm text-muted">{t(locale, "settings", "settings.delete.dialog.confirmHint")}</p>
        </div>
        {mutation.isError && (
          <div role="alert" className="mt-3 rounded-[8px] border border-danger bg-danger-soft p-3 text-sm text-danger">
            <p className="font-semibold">{t(locale, "settings", "settings.delete.dialog.errorHeading")}</p>
            <p>{t(locale, "settings", "settings.delete.dialog.errorBody")}</p>
          </div>
        )}
        <div className="mt-5 flex justify-end gap-3">
          <DialogClose
            disabled={mutation.isPending}
            className="inline-flex min-h-11 items-center justify-center rounded-[8px] border border-border bg-surface px-4 text-sm font-semibold text-text"
          >
            {t(locale, "settings", "settings.delete.dialog.cancelButton")}
          </DialogClose>
          <button
            type="button"
            data-testid="delete-account-confirm"
            disabled={confirmText !== confirmWord || mutation.isPending}
            onClick={handleConfirm}
            className="inline-flex min-h-11 items-center justify-center rounded-[8px] border border-danger bg-danger px-4 text-sm font-semibold text-bg disabled:opacity-60"
          >
            {mutation.isPending
              ? t(locale, "settings", "settings.delete.dialog.deletingButton")
              : t(locale, "settings", "settings.delete.dialog.confirmButton")}
          </button>
        </div>
      </DialogContent>
    </DialogRoot>
  );
}
