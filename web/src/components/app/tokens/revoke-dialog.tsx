"use client";

import { type ReactElement, useState } from "react";

import {
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogRoot,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { useRevokeToken } from "@/lib/queries/me";
import type { components } from "@/types/api";

import { DANGER_BUTTON, SECONDARY_BUTTON } from "./button-classes";

type PersonalToken = components["schemas"]["PersonalToken"];

/**
 * Revocation with confirmation (T091, F1). The dialog names the token it
 * is about to revoke, with its creation date: a bare "are you sure?" is
 * how the wrong token gets revoked when two share a name.
 *
 * Its trigger lives inside the dialog so Radix restores focus to that
 * row's button on cancel (T091 step 4) without the list wiring it.
 */
export function RevokeTokenDialog({
  locale,
  token,
  created,
  lastUsed,
}: {
  readonly locale: Locale;
  readonly token: PersonalToken;
  readonly created: string;
  readonly lastUsed: string;
}): ReactElement {
  const [open, setOpen] = useState(false);
  const [failed, setFailed] = useState(false);
  const revoke = useRevokeToken();

  function handleOpenChange(next: boolean): void {
    setOpen(next);
    if (!next) setFailed(false);
  }

  return (
    <DialogRoot open={open} onOpenChange={handleOpenChange}>
      <DialogTrigger
        data-testid={`token-revoke-${token.id}`}
        aria-label={t(locale, "connect", "tokens.revokeNamed", { name: token.name, created })}
        className={DANGER_BUTTON}
      >
        {t(locale, "connect", "tokens.revoke")}
      </DialogTrigger>
      <DialogContent>
        <DialogTitle className="font-display text-xl font-bold text-text">
          {t(locale, "connect", "revoke.heading")}
        </DialogTitle>
        <DialogDescription className="pt-2 text-sm text-muted">
          <span className="font-semibold text-text">{token.name}</span>{" "}
          {t(locale, "connect", "revoke.meta", { created, lastUsed })}
        </DialogDescription>
        <p className="py-4 text-sm text-text">{t(locale, "connect", "revoke.consequence")}</p>
        {/* A revocation that failed must say so: a user who believes a
            live token is dead has a security misconception, which is
            worse than an error message (T091 step 5). */}
        {failed && (
          <p role="alert" data-testid="token-revoke-error" className="pb-4 text-sm text-danger">
            {t(locale, "connect", "revoke.failed")}
          </p>
        )}
        <div className="flex flex-wrap justify-end gap-2">
          <DialogClose className={SECONDARY_BUTTON}>{t(locale, "connect", "revoke.cancel")}</DialogClose>
          <button
            type="button"
            data-testid={`token-revoke-confirm-${token.id}`}
            disabled={revoke.isPending}
            className={DANGER_BUTTON}
            onClick={() => {
              setFailed(false);
              revoke.mutate(token.id, {
                onSuccess: () => {
                  handleOpenChange(false);
                },
                onError: () => {
                  setFailed(true);
                },
              });
            }}
          >
            {revoke.isPending ? t(locale, "connect", "revoke.confirming") : t(locale, "connect", "revoke.confirm")}
          </button>
        </div>
      </DialogContent>
    </DialogRoot>
  );
}
