"use client";

import { useId } from "react";

import { t } from "@/i18n/dictionaries";
import { type Locale, localeNativeName, SUPPORTED_LOCALES } from "@/i18n/locales";

import { ChevronDownIcon } from "./icons";
import { useSwitchLocale } from "./locale-menu";

/**
 * The phone drawer's language control (docs/design: `<select id="lang-m">`,
 * 44 px, radius 10, chevron on the right). Picking a language navigates to the
 * same page's URL in that language. With `visibleLabel` the label shows beside
 * the select (the landing's inline menu), otherwise it is for screen readers.
 */
export function LanguageSelect({
  locale,
  visibleLabel = false,
}: {
  readonly locale: Locale;
  readonly visibleLabel?: boolean;
}): React.ReactElement {
  const id = useId();
  const switchTo = useSwitchLocale(locale);
  const label = t(locale, "common", "localeMenu.label");

  return (
    <>
      <label htmlFor={id} className={visibleLabel ? "text-[15px] text-muted" : "sr-only"}>
        {label}
      </label>
      <span className="relative inline-flex items-center">
        <select
          id={id}
          value={locale}
          onChange={(event) => {
            const target = SUPPORTED_LOCALES.find((candidate) => candidate === event.target.value);
            if (target !== undefined) {
              switchTo(target);
            }
          }}
          className="h-11 min-w-0 flex-1 cursor-pointer appearance-none rounded-[10px] border border-border bg-surface pr-10 pl-3 text-sm font-medium text-text"
        >
          {SUPPORTED_LOCALES.map((candidate) => (
            <option key={candidate} value={candidate}>
              {localeNativeName(candidate)}
            </option>
          ))}
        </select>
        <ChevronDownIcon className="pointer-events-none absolute top-1/2 right-3.5 -mt-[7px] text-muted" />
      </span>
    </>
  );
}
