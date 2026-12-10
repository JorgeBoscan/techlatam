"use client";

import type { ReactElement } from "react";

import { TagInput } from "@/components/ui/tag-input";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import { tagMessages } from "./form-kit";
import { formatLanguageTag, type LanguageEntry, parseLanguageTag, suggestLanguages } from "./language-tags";
import { PROFILE_BOUNDS } from "./profile-document";

interface LanguageTagsFieldProps {
  locale: Locale;
  label: string;
  description: string;
  value: readonly LanguageEntry[];
  onChange: (next: LanguageEntry[]) => void;
  /** Shown under the field, with `aria-invalid` and the danger border (a required field left empty). */
  error?: string | undefined;
}

/**
 * The languages as tags, "Spanish (native)" (`Onboarding.dc.html`, `Profile.dc.html`), added only by picking a
 * language and level from the suggestions as the user types (maintainer, v0-27): typed text that matches no option
 * is never a tag. A language picked again at another level replaces its tag. Used by step 1 and by the Profile page,
 * which keep the same `{ code, level }` entries.
 */
export function LanguageTagsField({
  locale,
  label,
  description,
  value,
  onChange,
  error,
}: Readonly<LanguageTagsFieldProps>): ReactElement {
  function handleChange(next: string[]): void {
    const entries: LanguageEntry[] = [];
    for (const entry of next.map(parseLanguageTag)) {
      if (entry === undefined) continue;
      const known = entries.findIndex((other) => other.code === entry.code);
      if (known === -1) entries.push(entry);
      else entries.splice(known, 1, entry);
    }
    onChange(entries);
  }

  return (
    <TagInput
      label={label}
      description={description}
      error={error}
      placeholder={t(locale, "onboarding", "profile.languagesPlaceholder")}
      value={value.map((entry) => formatLanguageTag(locale, entry))}
      onChange={handleChange}
      maxItems={PROFILE_BOUNDS.languages.maxItems}
      {...tagMessages(locale)}
      suggest={{
        options: (draft) => suggestLanguages(locale, draft).map((entry) => formatLanguageTag(locale, entry)),
        noMatchMessage: t(locale, "onboarding", "profile.languagePick"),
        listLabel: t(locale, "onboarding", "profile.languageSuggestions"),
      }}
    />
  );
}
