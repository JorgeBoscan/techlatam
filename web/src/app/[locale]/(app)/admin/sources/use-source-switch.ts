"use client";

import { useState } from "react";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { failureCodeOf, useSetSourceEnabled } from "@/lib/queries/admin-companies";

import { sourceName } from "../admin-table";

export interface SourceSwitch {
  /** The source whose switch is being changed, if any. */
  readonly pending: string | undefined;
  /** The sentence of each source whose switch was refused, by source key. */
  readonly errors: ReadonlyMap<string, string>;
  readonly toggle: (source: string, enabled: boolean) => void;
}

/** The Job boards card's switches: `PUT …/enabled`, both lists read again after it; a refusal stays under its own row. */
export function useSourceSwitch(locale: Locale): SourceSwitch {
  const mutation = useSetSourceEnabled();
  const [errors, setErrors] = useState<ReadonlyMap<string, string>>(new Map());
  return {
    pending: mutation.isPending ? mutation.variables.source : undefined,
    errors,
    toggle: (source, enabled) => {
      if (mutation.isPending) return;
      setErrors((prev) => new Map([...prev].filter(([key]) => key !== source)));
      mutation.mutate(
        { source, enabled },
        {
          onError: (error) => {
            const message =
              failureCodeOf(error) === "host_site"
                ? t(locale, "admin", "boards.error.hostSite", { source: sourceName(source) })
                : t(locale, "admin", "boards.error.failed");
            setErrors((prev) => new Map(prev).set(source, message));
          },
        },
      );
    },
  };
}
