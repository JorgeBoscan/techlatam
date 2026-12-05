"use client";

import { type ReactElement, useRef, useState } from "react";

import { DIALOG_DANGER_BUTTON, DIALOG_SECONDARY_BUTTON, PAGE_SECONDARY_BUTTON } from "@/components/ui/button-classes";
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
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { useRevokeToken } from "@/lib/queries/me";
import type { components } from "@/types/api";

type PersonalToken = components["schemas"]["PersonalToken"];

/** Where focus goes after a revocation: the row (and so the Revoke button) is gone, so the section heading. */
export const TOKENS_HEADING_ID = "tokens-heading";

/** TokenRevoke.dc.html: title and close, the token's name and metadata, the consequence, Cancel and the danger button. */
function RevokeContent({
  locale,
  token,
  created,
  lastUsed,
  failed,
  pending,
  onConfirm,
  onCloseAutoFocus,
}: {
  readonly locale: Locale;
  readonly token: PersonalToken;
  readonly created: string;
  readonly lastUsed: string | undefined;
  readonly failed: boolean;
  readonly pending: boolean;
  readonly onConfirm: () => void;
  readonly onCloseAutoFocus: (event: Event) => void;
}): ReactElement {
  return (
    <DialogContent maxWidth={480} onCloseAutoFocus={onCloseAutoFocus}>
      <DialogHeader>
        <DialogTitle>{t(locale, "connect", "revoke.heading")}</DialogTitle>
        <DialogCloseButton label={t(locale, "connect", "revoke.close")} />
      </DialogHeader>
      <DialogDescription className="text-text">
        <strong>{token.name}</strong>{" "}
        {lastUsed === undefined
          ? t(locale, "connect", "revoke.metaNever", { created })
          : t(locale, "connect", "revoke.meta", { created, lastUsed })}
      </DialogDescription>
      <p className="m-0 text-[15px] leading-[1.6] text-muted">{t(locale, "connect", "revoke.consequence")}</p>
      {/* A revocation that failed must say so: a user who believes a
          live token is dead has a security misconception, which is
          worse than an error message (T091 step 5). */}
      {failed && (
        <p role="alert" data-testid="token-revoke-error" className="m-0 text-[15px] leading-[1.6] text-danger">
          {t(locale, "connect", "revoke.failed")}
        </p>
      )}
      <DialogFooter>
        <DialogClose className={DIALOG_SECONDARY_BUTTON}>{t(locale, "connect", "revoke.cancel")}</DialogClose>
        <button
          type="button"
          data-testid={`token-revoke-confirm-${token.id}`}
          aria-disabled={pending}
          className={DIALOG_DANGER_BUTTON}
          onClick={onConfirm}
        >
          {pending ? t(locale, "connect", "revoke.confirming") : t(locale, "connect", "revoke.confirm")}
        </button>
      </DialogFooter>
    </DialogContent>
  );
}

/**
 * Revocation with confirmation (T091, F1; TokenRevoke.dc.html). The dialog names the token it is about to revoke, with
 * its creation date: a bare "are you sure?" is how the wrong token gets revoked when two share a name.
 *
 * Its trigger lives inside the dialog so Radix restores focus to that row's button on cancel (T091 step 4). After a
 * revocation the row is removed, so the trigger is gone: focus goes to the "Your tokens" heading instead of falling
 * to the page body. The confirm button uses `aria-disabled` while the request runs, so it keeps the focus.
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
  /** Formatted last use, or `undefined` for a token never used. */
  readonly lastUsed: string | undefined;
}): ReactElement {
  const [open, setOpen] = useState(false);
  const [failed, setFailed] = useState(false);
  const revoked = useRef(false);
  const revoke = useRevokeToken();

  function handleOpenChange(next: boolean): void {
    setOpen(next);
    if (!next) setFailed(false);
  }

  function confirm(): void {
    if (revoke.isPending) return;
    setFailed(false);
    revoke.mutate(token.id, {
      onSuccess: () => {
        revoked.current = true;
        handleOpenChange(false);
      },
      onError: () => {
        setFailed(true);
      },
    });
  }

  return (
    <DialogRoot open={open} onOpenChange={handleOpenChange}>
      <DialogTrigger
        data-testid={`token-revoke-${token.id}`}
        aria-label={t(locale, "connect", "tokens.revokeNamed", { name: token.name, created })}
        className={PAGE_SECONDARY_BUTTON}
      >
        {t(locale, "connect", "tokens.revoke")}
      </DialogTrigger>
      <RevokeContent
        locale={locale}
        token={token}
        created={created}
        lastUsed={lastUsed}
        failed={failed}
        pending={revoke.isPending}
        onConfirm={confirm}
        onCloseAutoFocus={(event) => {
          if (!revoked.current) return;
          event.preventDefault();
          document.getElementById(TOKENS_HEADING_ID)?.focus();
        }}
      />
    </DialogRoot>
  );
}
