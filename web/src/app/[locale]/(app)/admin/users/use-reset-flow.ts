"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import { useState } from "react";

import type { Locale } from "@/i18n/locales";
import { type AdminUserRow, useResetAction } from "@/lib/queries/admin";
import { useSession } from "@/lib/queries/me";

import { clearProfileDraft } from "../../profile/profile-form-state";
import { failureCode, type Outcome } from "./use-user-actions";

/** What the reset dialog is open for: the row and the button focus goes back to. */
export interface ResetTarget {
  readonly row: AdminUserRow;
  readonly trigger: HTMLElement | null;
}

export interface ResetFlow {
  readonly target: ResetTarget | undefined;
  readonly pending: boolean;
  /** The server's refusal as an error code, `undefined` when there is none. */
  readonly failure: string | undefined;
  readonly open: (row: AdminUserRow, trigger: HTMLElement | null) => void;
  readonly close: () => void;
  readonly confirm: () => void;
}

/**
 * The Reset account flow of the page. On success for another account the dialog closes and the page's status line
 * says so. When the account is the signed-in one (compared by id, never by email) the browser forgets it too: every
 * cached response and the profile draft are dropped and the admin lands on onboarding, still signed in.
 */
export function useResetFlow(locale: Locale, announce: (outcome: Outcome | undefined) => void): ResetFlow {
  const selfId = useSession().data?.id;
  const [target, setTarget] = useState<ResetTarget | undefined>(undefined);
  const queryClient = useQueryClient();
  const router = useRouter();
  const act = useResetAction();

  function close(): void {
    setTarget(undefined);
    act.reset();
  }

  return {
    target,
    pending: act.isPending,
    failure: failureCode(act.error),
    open: (row, trigger) => {
      announce(undefined);
      setTarget({ row, trigger });
    },
    close,
    confirm: () => {
      if (!target || act.isPending) return;
      const { row } = target;
      act.mutate(
        { id: row.id },
        {
          onSuccess: () => {
            if (row.id === selfId) {
              close();
              queryClient.clear();
              clearProfileDraft();
              router.replace(`/${locale}/onboarding`);
              return;
            }
            announce({ email: row.email, action: "reset", signedOut: true });
            close();
          },
        },
      );
    },
  };
}
