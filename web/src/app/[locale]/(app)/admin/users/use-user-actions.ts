"use client";

import { useState } from "react";

import { ApiError } from "@/lib/api-client";
import { type AdminUserRow, useBanAction } from "@/lib/queries/admin";

import type { RowAction } from "./users-table";

/** What the dialog is open for: the row, the action and the button focus goes back to. */
export interface Target {
  readonly row: AdminUserRow;
  readonly action: RowAction;
  readonly trigger: HTMLElement | null;
}

/** What the last ban, unban or reset did, said in a live region. */
export interface Outcome {
  readonly email: string;
  readonly action: RowAction | "reset" | "grant" | "revoke" | "letIn";
  readonly signedOut: boolean;
}

export interface UserActions {
  readonly target: Target | undefined;
  readonly outcome: Outcome | undefined;
  readonly pending: boolean;
  /** The server's refusal as an error code (`cannot_ban_admin`, `conflict`, ...), `undefined` when there is none. */
  readonly failure: string | undefined;
  readonly open: (row: AdminUserRow, action: RowAction, trigger: HTMLElement | null) => void;
  readonly close: () => void;
  /** Sets or clears (`undefined`) the line the live region says. */
  readonly announce: (outcome: Outcome | undefined) => void;
  readonly confirm: (reason: string) => void;
}

export function failureCode(error: Error | null): string | undefined {
  if (error === null) return undefined;
  return error instanceof ApiError ? error.code : "unknown";
}

/** The ban and unban flow of the page: which row the dialog is for, the request, and its outcome. */
export function useUserActions(): UserActions {
  const [target, setTarget] = useState<Target | undefined>(undefined);
  const [outcome, setOutcome] = useState<Outcome | undefined>(undefined);
  const act = useBanAction();

  function close(): void {
    setTarget(undefined);
    act.reset();
  }

  return {
    target,
    outcome,
    pending: act.isPending,
    failure: failureCode(act.error),
    open: (row, action, trigger) => {
      setOutcome(undefined);
      setTarget({ row, action, trigger });
    },
    close,
    announce: setOutcome,
    confirm: (reason) => {
      if (!target || act.isPending) return;
      const { row, action } = target;
      act.mutate(
        { id: row.id, reason, action },
        {
          onSuccess: (result) => {
            // Only a ban answers `signed_out`; an unban has nothing to sign out.
            setOutcome({ email: row.email, action, signedOut: !("signed_out" in result) || result.signed_out });
            close();
          },
        },
      );
    },
  };
}
