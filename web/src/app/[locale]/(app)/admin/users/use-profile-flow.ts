"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { flushSync } from "react-dom";

import { type AdminUserProfile, type AdminUserRow, useOpenUserProfile } from "@/lib/queries/admin";

import { failureCode } from "./use-user-actions";

/** What the reason dialog is open for: the row and the button focus goes back to. */
export interface ProfileTarget {
  readonly row: AdminUserRow;
  readonly trigger: HTMLElement | null;
}

/** The opened support view: whose profile it is and the profile (`null`: the user has none). Never cached. */
export interface OpenedProfile {
  readonly row: AdminUserRow;
  readonly profile: AdminUserProfile["profile"];
  /** The Open profile button: where focus goes when the card closes. */
  readonly trigger: HTMLElement | null;
}

export interface ProfileFlow {
  readonly target: ProfileTarget | undefined;
  readonly opened: OpenedProfile | undefined;
  readonly pending: boolean;
  /** The server's refusal as an error code, `undefined` when there is none. */
  readonly failure: string | undefined;
  readonly open: (row: AdminUserRow, trigger: HTMLElement | null) => void;
  readonly confirm: (reason: string) => void;
  /** Closes the reason dialog and the profile card: the profile and the reason are dropped. */
  readonly close: () => void;
}

/**
 * Drops the profile when the page is left: on `pagehide` (rendered before it returns, as the page may be frozen into
 * the bfcache right after) and on unmount. `close` also runs when the picked user or the tab changes.
 */
function useDropOnLeave(close: () => void, reset: () => void): void {
  useEffect(() => {
    const clearNow = (): void => {
      flushSync(close);
    };
    window.addEventListener("pagehide", clearNow);
    return () => {
      window.removeEventListener("pagehide", clearNow);
      reset();
    };
  }, [close, reset]);
}

/**
 * The Open profile flow of the page (F11). The profile lives only in this component's state: the request is a
 * mutation with `gcTime: 0` that is reset the moment the answer is taken, so no cache holds it. It is dropped on
 * close, when another user or tab is picked, on unmount and on `pagehide` (a back navigation restores React state from
 * the bfcache). Every open needs a new reason.
 */
export function useProfileFlow(scope: string | undefined, tab: string): ProfileFlow {
  const [target, setTarget] = useState<ProfileTarget | undefined>(undefined);
  const [opened, setOpened] = useState<OpenedProfile | undefined>(undefined);
  const act = useOpenUserProfile();
  const { reset } = act;

  const close = useCallback((): void => {
    setTarget(undefined);
    setOpened(undefined);
    reset();
  }, [reset]);

  useDropOnLeave(close, reset);

  const picked = useRef({ scope, tab });
  useEffect(() => {
    if (picked.current.scope === scope && picked.current.tab === tab) return;
    picked.current = { scope, tab };
    close();
  }, [scope, tab, close]);

  return {
    target,
    opened,
    pending: act.isPending,
    failure: failureCode(act.error),
    open: (row, trigger) => {
      setOpened(undefined);
      setTarget({ row, trigger });
    },
    close,
    confirm: (reason) => {
      if (!target || act.isPending) return;
      const { row, trigger } = target;
      act.mutate(
        { id: row.id, reason },
        {
          onSuccess: (data) => {
            setTarget(undefined);
            setOpened({ row, profile: data.profile, trigger });
            reset();
          },
        },
      );
    },
  };
}
