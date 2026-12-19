"use client";

import { useState } from "react";

import type { Locale } from "@/i18n/locales";
import { type AdminCompany, type CompanyAction, useCompanyAction } from "@/lib/queries/admin-companies";

import { companyErrorMessage, isFinalRefusal, rowKey } from "./companies-model";

/** A row's last refusal as a sentence; `final` when nothing on the page can fix it (so the row offers no retry). */
export interface RowError {
  readonly message: string;
  readonly final: boolean;
}

export interface CompanyActions {
  /** The row whose request is running, if any: every row's button waits for it. */
  readonly pendingKey: string | undefined;
  /** Each row whose last action was refused, by `rowKey`. */
  readonly errors: ReadonlyMap<string, RowError>;
  readonly run: (action: CompanyAction, company: AdminCompany) => void;
}

/** Activate, Disable and Check of the page: one request at a time, each row keeping the sentence of its own refusal. */
export function useCompanyActions(locale: Locale, now: string): CompanyActions {
  const mutation = useCompanyAction();
  const [errors, setErrors] = useState<ReadonlyMap<string, RowError>>(new Map());
  return {
    pendingKey: mutation.isPending ? rowKey(mutation.variables) : undefined,
    errors,
    run: (action, company) => {
      if (mutation.isPending) return;
      const key = rowKey(company);
      setErrors((prev) => new Map([...prev].filter(([k]) => k !== key)));
      mutation.mutate(
        { action, source: company.source, board: company.board },
        {
          onError: (error) => {
            const refused = {
              message: companyErrorMessage(locale, error, { name: company.name, action }, now),
              final: isFinalRefusal(error),
            };
            setErrors((prev) => new Map(prev).set(key, refused));
          },
        },
      );
    },
  };
}
