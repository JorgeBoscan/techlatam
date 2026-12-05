"use client";

import type { ReactElement } from "react";
import { useState } from "react";

import { FormCard, IssueList, SecondaryButton } from "@/components/app/forms/form-kit";
import {
  MAX_PASTE_CHARS,
  parseProfilePaste,
  type Profile,
  type ProfileIssue,
} from "@/components/app/forms/profile-document";
import { Field } from "@/components/ui/field";
import { Textarea } from "@/components/ui/textarea";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

const SMALL_BUTTON =
  "inline-flex min-h-11 items-center justify-center gap-2 whitespace-nowrap rounded-[8px] border px-3.5 py-[9px] " +
  "text-sm font-semibold focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent-text";
const SECONDARY_SMALL = `${SMALL_BUTTON} border-border bg-surface text-text`;

function SourceCard({
  title,
  body,
  children,
}: Readonly<{ title: string; body: string; children: ReactElement }>): ReactElement {
  return (
    <FormCard className="flex flex-[1_1_240px] flex-col">
      <div className="flex flex-auto flex-col items-start gap-2">
        <strong className="text-text">{title}</strong>
        <p className="m-0 text-[13px] leading-[1.6] text-muted">{body}</p>
        <div className="mt-auto flex flex-wrap items-center gap-2 pt-2">{children}</div>
      </div>
    </FormCard>
  );
}

interface SourcesProps {
  locale: Locale;
  onEditBelow: () => void;
  pasteOpen: boolean;
  onTogglePaste: () => void;
}

/**
 * The three ways to fill the profile (`Profile.dc.html`): upload a CV (F12, after v0, so disabled with its chip),
 * fill the form (focuses the first field) and paste a profile (opens the paste card).
 */
export function ProfileSources({
  locale,
  onEditBelow,
  pasteOpen,
  onTogglePaste,
}: Readonly<SourcesProps>): ReactElement {
  return (
    <div className="flex flex-wrap gap-3">
      <SourceCard
        title={t(locale, "onboarding", "profilePage.uploadTitle")}
        body={t(locale, "onboarding", "profilePage.uploadBody")}
      >
        <>
          <button
            type="button"
            disabled
            className={`${SMALL_BUTTON} border-accent bg-accent text-on-accent disabled:opacity-60`}
          >
            {t(locale, "onboarding", "profilePage.uploadButton")}
          </button>
          <span className="inline-flex items-center gap-1.5 rounded-full bg-chip px-2.5 py-1 text-xs font-medium text-muted">
            {t(locale, "onboarding", "profilePage.uploadChip")}
          </span>
        </>
      </SourceCard>
      <SourceCard
        title={t(locale, "onboarding", "profilePage.formTitle")}
        body={t(locale, "onboarding", "profilePage.formBody")}
      >
        <button type="button" onClick={onEditBelow} className={SECONDARY_SMALL}>
          {t(locale, "onboarding", "profilePage.formButton")}
        </button>
      </SourceCard>
      <SourceCard
        title={t(locale, "onboarding", "profilePage.pasteTitle")}
        body={t(locale, "onboarding", "profilePage.pasteBody")}
      >
        <button type="button" aria-expanded={pasteOpen} onClick={onTogglePaste} className={SECONDARY_SMALL}>
          {t(locale, "onboarding", "profilePage.pasteButton")}
        </button>
      </SourceCard>
    </div>
  );
}

/**
 * "Paste JSON" opens this card. The document is checked here with the same validator step 1 uses, then loaded into
 * the form below, not saved: "Save profile" stays the one place that writes.
 */
export function PasteCard({
  locale,
  onApply,
  onClose,
}: Readonly<{ locale: Locale; onApply: (profile: Profile) => void; onClose: () => void }>): ReactElement {
  const [text, setText] = useState("");
  const [issues, setIssues] = useState<readonly ProfileIssue[]>([]);
  return (
    <FormCard className="flex flex-col gap-4" data-testid="profile-paste-card">
      <Field
        label={t(locale, "onboarding", "profile.pasteLabel")}
        description={t(locale, "onboarding", "profile.pasteHint", { max: MAX_PASTE_CHARS })}
      >
        <Textarea
          rows={8}
          maxLength={MAX_PASTE_CHARS}
          placeholder={t(locale, "onboarding", "profile.pastePlaceholder")}
          value={text}
          onChange={(event) => {
            setText(event.target.value);
          }}
          className="font-mono"
        />
      </Field>
      <IssueList locale={locale} title={t(locale, "onboarding", "profile.issuesTitle")} issues={issues} />
      <div className="flex flex-wrap gap-2">
        <button
          type="button"
          onClick={() => {
            const result = parseProfilePaste(text);
            setIssues(result.ok ? [] : result.issues);
            if (result.ok) onApply(result.profile);
          }}
          className={`${SMALL_BUTTON} border-accent bg-accent text-on-accent`}
        >
          {t(locale, "onboarding", "profilePage.pasteApply")}
        </button>
        <SecondaryButton type="button" onClick={onClose} className="min-h-11 rounded-[8px] px-3.5 py-[9px] text-sm">
          {t(locale, "onboarding", "profilePage.pasteCancel")}
        </SecondaryButton>
      </div>
    </FormCard>
  );
}
