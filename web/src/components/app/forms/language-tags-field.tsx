"use client";

import type { ReactElement } from "react";
import { useState } from "react";

import { TagInput } from "@/components/ui/tag-input";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import { tagMessages } from "./form-kit";
import { formatLanguageTag, type LanguageEntry, parseLanguageTag } from "./language-tags";
import { PROFILE_BOUNDS } from "./profile-document";

interface LanguageTagsFieldProps {
  locale: Locale;
  label: string;
  description: string;
  placeholder: string;
  value: readonly LanguageEntry[];
  onChange: (next: LanguageEntry[]) => void;
}

/**
 * The languages as tags, "Spanish (native)" (`Onboarding.dc.html`, `Profile.dc.html`). What is typed is read into
 * a code and a level; a tag that cannot be read is not added and says so, so the form never holds a code the
 * user did not write. Used by step 1 and by the Profile page, which keep the same `{ code, level }` entries.
 */
export function LanguageTagsField({
  locale,
  label,
  description,
  placeholder,
  value,
  onChange,
}: Readonly<LanguageTagsFieldProps>): ReactElement {
  const [unreadable, setUnreadable] = useState<string | undefined>(undefined);

  function handleChange(next: string[]): void {
    const entries: LanguageEntry[] = [];
    let rejected: string | undefined;
    for (const tag of next) {
      const entry = parseLanguageTag(tag);
      if (entry === undefined) rejected = tag;
      else if (!entries.some((known) => known.code === entry.code && known.level === entry.level)) entries.push(entry);
    }
    setUnreadable(rejected);
    onChange(entries);
  }

  return (
    <TagInput
      label={label}
      description={description}
      placeholder={placeholder}
      error={
        unreadable === undefined
          ? undefined
          : t(locale, "onboarding", "profile.languageUnreadable", { value: unreadable })
      }
      value={value.map((entry) => formatLanguageTag(locale, entry))}
      onChange={handleChange}
      maxItems={PROFILE_BOUNDS.languages.maxItems}
      {...tagMessages(locale)}
    />
  );
}
