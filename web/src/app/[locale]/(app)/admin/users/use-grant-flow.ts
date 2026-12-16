"use client";

import { useState } from "react";

import { type AdminUserRow, useGrantAction } from "@/lib/queries/admin";

import { failureCode, type Outcome } from "./use-user-actions";

export type GrantAction = "grant" | "revoke" | "letIn";

/** What the grant dialog is open for: the row, which of grant, revoke or let-in it is, and the button focus goes back to. */
export interface GrantTarget {
  readonly row: AdminUserRow;
  readonly action: GrantAction;
  readonly trigger: HTMLElement | null;
}

export interface GrantFlow {
  readonly target: GrantTarget | undefined;
  readonly pending: boolean;
  /** The server's refusal as an error code, `undefined` when there is none. */
  readonly failure: string | undefined;
  readonly open: (row: AdminUserRow, action: GrantAction, trigger: HTMLElement | null) => void;
  readonly close: () => void;
  readonly confirm: (note: string) => void;
}

/**
 * The Grant, Revoke AI access and Let in flow of the page (one dialog frame): which row the dialog is for, the request
 * and what it said. The mutation reads the list again after any 409, grant and revoke included, so the row shows its
 * real status.
 */
export function useGrantFlow(announce: (outcome: Outcome | undefined) => void): GrantFlow {
  const [target, setTarget] = useState<GrantTarget | undefined>(undefined);
  const act = useGrantAction();

  function close(): void {
    setTarget(undefined);
    act.reset();
  }

  return {
    target,
    pending: act.isPending,
    failure: failureCode(act.error),
    open: (row, action, trigger) => {
      announce(undefined);
      setTarget({ row, action, trigger });
    },
    close,
    confirm: (note) => {
      if (!target || act.isPending) return;
      const { row, action } = target;
      act.mutate(
        { id: row.id, action, note },
        {
          onSuccess: () => {
            announce({ email: row.email, action, signedOut: true });
            close();
          },
        },
      );
    },
  };
}
