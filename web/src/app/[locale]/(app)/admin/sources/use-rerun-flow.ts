"use client";

import { useState } from "react";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { type AdminSources, rerunConflictOf, useRerunSource } from "@/lib/queries/admin";

import { sourceName } from "../admin-sources";
import { timeLeft } from "./time-left";

/** What the confirm dialog is open for: the source and the row button focus goes back to. */
interface RerunTarget {
  readonly source: string;
  readonly trigger: HTMLElement | null;
}

export interface RerunFlow {
  readonly target: RerunTarget | undefined;
  readonly pending: boolean;
  /** The refusal or failure as a sentence, `undefined` when there is none. */
  readonly failure: string | undefined;
  readonly open: (source: string, trigger: HTMLElement | null) => void;
  readonly close: () => void;
  readonly confirm: () => void;
}

/** The sentence for a refused (409) or failed re-run: each refusal names its reason, anything else is "could not start". */
function failureMessage(locale: Locale, error: unknown, source: string, data: AdminSources | undefined): string {
  const conflict = rerunConflictOf(error);
  const name = sourceName(source);
  const wait = data ? timeLeft(locale, conflict?.next_rerun_at, data.generated_at) : undefined;
  if (conflict?.reason === "cooldown") {
    // A stale or past `next_rerun_at` leaves no time to name: the sentence says to try later.
    return wait
      ? t(locale, "admin", "sources.error.cooldown", { time: wait })
      : t(locale, "admin", "sources.error.cooldownLater");
  }
  if (conflict?.reason === "running") return t(locale, "admin", "sources.error.running", { source: name });
  if (conflict?.reason === "disabled") return t(locale, "admin", "sources.error.disabled", { source: name });
  return t(locale, "admin", "sources.error.failed");
}

/** The Re-run flow of the page: which source the dialog is for, the request and what it said. */
export function useRerunFlow(locale: Locale, data: AdminSources | undefined): RerunFlow {
  const [target, setTarget] = useState<RerunTarget | undefined>(undefined);
  const rerun = useRerunSource();

  function close(): void {
    setTarget(undefined);
    rerun.reset();
  }

  return {
    target,
    pending: rerun.isPending,
    failure: target && rerun.error ? failureMessage(locale, rerun.error, target.source, data) : undefined,
    open: (source, trigger) => {
      setTarget({ source, trigger });
    },
    close,
    confirm: () => {
      if (!target || rerun.isPending) return;
      rerun.mutate(target.source, { onSuccess: close });
    },
  };
}
