"use client";

import type { ReactElement } from "react";
import { useId, useState } from "react";

import { IssueList } from "@/components/app/forms/form-kit";
import { parseProfilePaste, type Profile, type ProfileIssue } from "@/components/app/forms/profile-document";
import { PastePanel } from "@/components/app/forms/profile-methods";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

const APPLY_BUTTON =
  "inline-flex min-h-11 items-center justify-center self-start whitespace-nowrap rounded-[8px] border border-accent " +
  "bg-accent px-3.5 py-[9px] text-sm font-semibold text-on-accent focus-visible:outline-2 focus-visible:outline-offset-2 " +
  "focus-visible:outline-accent-text";

/**
 * The Profile page's "Paste a profile" method (v0-31): onboarding step 1's prompt box and paste card, the same
 * component, with "Use this profile" inside the card. The document is checked with the same validator onboarding uses,
 * then loaded into the short form, not saved: "Save profile" stays the one place that writes.
 */
export function ProfilePaste({
  locale,
  onApply,
}: Readonly<{ locale: Locale; onApply: (profile: Profile) => void }>): ReactElement {
  const id = useId();
  const [text, setText] = useState("");
  const [issues, setIssues] = useState<readonly ProfileIssue[]>([]);
  return (
    <PastePanel locale={locale} id={id} value={text} onChange={setText}>
      <IssueList locale={locale} title={t(locale, "onboarding", "profile.issuesTitle")} issues={issues} />
      <button
        type="button"
        onClick={() => {
          const result = parseProfilePaste(text);
          setIssues(result.ok ? [] : result.issues);
          if (result.ok) onApply(result.profile);
        }}
        className={APPLY_BUTTON}
      >
        {t(locale, "onboarding", "profilePage.pasteApply")}
      </button>
    </PastePanel>
  );
}
