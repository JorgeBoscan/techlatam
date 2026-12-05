"use client";

import { useRouter } from "next/navigation";
import type { ReactElement } from "react";
import { useEffect, useId, useState } from "react";

import { cn } from "@/components/ui/cn";
import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Select } from "@/components/ui/select";
import { TagInput } from "@/components/ui/tag-input";
import { Textarea } from "@/components/ui/textarea";
import { t } from "@/i18n/dictionaries";
import { type Locale, localePath } from "@/i18n/locales";
import { useProfile, useUpdateProfile } from "@/lib/queries/me";

import {
  ButtonLink,
  FormCard,
  IssueList,
  PrimaryButton,
  StepActions,
  StepIntro,
  SubmitError,
  tagMessages,
  tagPlaceholder,
} from "./form-kit";
import { parseLanguageTag } from "./language-tags";
import { LanguageTagsField } from "./language-tags-field";
import { SENIORITY_OPTIONS } from "./onboarding-options";
import { stepPath, todayPath } from "./onboarding-steps";
import {
  EMPTY_PROFILE_FORM,
  MAX_PASTE_CHARS,
  mergeFormProfile,
  parseProfilePaste,
  type Profile,
  PROFILE_BOUNDS,
  type ProfileFormValues,
  profileFromForm,
  type ProfileIssue,
  profileToForm,
} from "./profile-document";

type Method = "form" | "paste" | "connect" | "upload";

interface ProfileFormProps {
  locale: Locale;
}

interface FieldsProps {
  locale: Locale;
  values: ProfileFormValues;
  field: <K extends keyof ProfileFormValues>(key: K, value: ProfileFormValues[K]) => void;
}

const GRID = "grid grid-cols-[repeat(auto-fit,minmax(200px,1fr))] gap-4";
const CARD_HEADING = "m-0 font-display text-xl font-bold leading-[1.2] tracking-[-0.01em] text-text";

/** Target titles, seniority and years: the first row of `Onboarding.dc.html`'s profile card. */
function IdentityFields({ locale, values, field }: Readonly<FieldsProps>): ReactElement {
  const seniorityId = useId();

  return (
    <div className={GRID}>
      <TagInput
        label={t(locale, "onboarding", "profile.targetTitlesLabel")}
        description={t(locale, "onboarding", "profile.targetTitlesHint")}
        placeholder={tagPlaceholder(locale)}
        value={values.target_titles}
        onChange={(next) => {
          field("target_titles", next);
        }}
        maxItems={PROFILE_BOUNDS.target_titles.maxItems}
        maxLength={PROFILE_BOUNDS.target_titles.maxLength}
        {...tagMessages(locale)}
      />
      <Field label={t(locale, "onboarding", "profile.seniorityLabel")} id={seniorityId}>
        <Select
          id={seniorityId}
          value={values.seniority}
          onChange={(event) => {
            field("seniority", event.target.value);
          }}
        >
          <option value="">{t(locale, "onboarding", "profile.seniorityPlaceholder")}</option>
          {SENIORITY_OPTIONS.map((option) => (
            <option key={option} value={option}>
              {t(locale, "onboarding", `seniorityOptions.${option}`)}
            </option>
          ))}
        </Select>
      </Field>
      <Field label={t(locale, "onboarding", "profile.yearsLabel")}>
        <Input
          type="text"
          inputMode="numeric"
          value={values.years_experience}
          onChange={(event) => {
            field("years_experience", event.target.value);
          }}
        />
      </Field>
    </div>
  );
}

/** Skills and languages, the second row of the card. Languages are held as `code:level` and drawn as tags. */
function SkillFields({ locale, values, field }: Readonly<FieldsProps>): ReactElement {
  const entries = values.languages.flatMap((tag) => parseLanguageTag(tag) ?? []);

  return (
    <div className={GRID}>
      <TagInput
        label={t(locale, "onboarding", "profile.skillsLabel")}
        description={t(locale, "onboarding", "profile.skillsHint")}
        placeholder={tagPlaceholder(locale)}
        value={values.skills}
        onChange={(next) => {
          field("skills", next);
        }}
        maxItems={PROFILE_BOUNDS.skills.maxItems}
        maxLength={PROFILE_BOUNDS.skills.maxLength}
        {...tagMessages(locale)}
      />
      <LanguageTagsField
        locale={locale}
        label={t(locale, "onboarding", "profile.languagesLabel")}
        description={t(locale, "onboarding", "profile.languagesHint")}
        placeholder={tagPlaceholder(locale)}
        value={entries}
        onChange={(next) => {
          field(
            "languages",
            next.map((entry) => `${entry.code}:${entry.level}`),
          );
        }}
      />
    </div>
  );
}

const METHODS = [
  { id: "form", title: "methodForm", hint: "methodFormHint" },
  { id: "paste", title: "methodPaste", hint: "methodPasteHint" },
  { id: "connect", title: "methodConnect", hint: "methodConnectHint" },
  { id: "upload", title: "methodUpload", hint: "methodUploadHint" },
] as const;

interface MethodPickerProps {
  locale: Locale;
  groupId: string;
  method: Method;
  onChange: (method: Method) => void;
}

/**
 * The four method cards of `Onboarding.dc.html`: a 20 px radio, a 16 / 600 title and a 14 px muted hint, in a
 * wrapping row (`flex: 1 1 200px`). The card is one label, so the whole card is the tap target; the radio is named by
 * the title alone and described by the hint. The CV upload is F12, after v0: its radio is disabled, as
 * its title says.
 */
function MethodPicker({ locale, groupId, method, onChange }: Readonly<MethodPickerProps>): ReactElement {
  return (
    <fieldset className="m-0 border-none p-0">
      <legend className="sr-only">{t(locale, "onboarding", "profile.methodLabel")}</legend>
      <div className="flex flex-wrap gap-3">
        {METHODS.map((candidate) => {
          const inputId = `${groupId}-${candidate.id}`;
          const disabled = candidate.id === "upload";
          return (
            <label
              key={candidate.id}
              className={cn(
                "box-border flex min-w-[200px] flex-[1_1_200px] flex-col gap-2.5 rounded-[18px] border border-border",
                "bg-surface p-4 has-[:focus-visible]:outline-2 has-[:focus-visible]:outline-offset-2",
                "has-[:focus-visible]:outline-accent-text min-[641px]:p-6",
                disabled ? "cursor-not-allowed" : "cursor-pointer",
              )}
            >
              <input
                type="radio"
                name={groupId}
                checked={method === candidate.id}
                disabled={disabled}
                aria-labelledby={`${inputId}-title`}
                aria-describedby={`${inputId}-hint`}
                onChange={() => {
                  onChange(candidate.id);
                }}
                className="m-0 size-5 accent-accent"
              />
              <span id={`${inputId}-title`} className="text-base font-semibold text-text">
                {t(locale, "onboarding", `profile.${candidate.title}`)}
              </span>
              <span id={`${inputId}-hint`} className="text-sm leading-[1.6] text-muted">
                {t(locale, "onboarding", `profile.${candidate.hint}`)}
              </span>
            </label>
          );
        })}
      </div>
    </fieldset>
  );
}

interface PastePanelProps {
  locale: Locale;
  id: string;
  value: string;
  onChange: (next: string) => void;
}

/** The JSON-paste twin of the form (T065): a `profile.v1` document, checked client-side for convenience only. */
function PastePanel({ locale, id, value, onChange }: Readonly<PastePanelProps>): ReactElement {
  return (
    <FormCard className="flex flex-col gap-4">
      <h2 className={CARD_HEADING}>{t(locale, "onboarding", "profile.cardHeading")}</h2>
      <Field
        id={id}
        label={t(locale, "onboarding", "profile.pasteLabel")}
        description={t(locale, "onboarding", "profile.pasteHint", { max: MAX_PASTE_CHARS })}
      >
        <Textarea
          id={id}
          rows={10}
          maxLength={MAX_PASTE_CHARS}
          placeholder={t(locale, "onboarding", "profile.pastePlaceholder")}
          value={value}
          onChange={(event) => {
            onChange(event.target.value);
          }}
          className="font-mono"
        />
      </Field>
    </FormCard>
  );
}

/** "Connect your AI assistant": the assistant builds the profile on the user's side, so this card points to where it is connected. */
function ConnectPanel({ locale }: Readonly<{ locale: Locale }>): ReactElement {
  return (
    <FormCard className="flex flex-col items-start gap-4">
      <h2 className={CARD_HEADING}>{t(locale, "onboarding", "profile.methodConnect")}</h2>
      <p className="m-0 text-sm leading-[1.6] text-muted">{t(locale, "onboarding", "profile.connectBody")}</p>
      <ButtonLink tone="secondary" href={`${localePath(locale)}/connect`} data-testid="profile-connect-link">
        {t(locale, "onboarding", "profile.connectLink")}
      </ButtonLink>
    </FormCard>
  );
}

/**
 * Step 1 (T065): the method cards, then the profile form or its JSON-paste twin, both ending at the same
 * `validateProfileDocument` so they cannot diverge. The CV upload card is drawn disabled (F12, after v0): no CV
 * is ever read here, and no field of this form can hold CV text or contact details.
 *
 * "The first profile is never blocked" (PRD F2): this component never renders a cooldown or 30-day message.
 */
export function ProfileForm({ locale }: Readonly<ProfileFormProps>): ReactElement {
  const router = useRouter();
  const existing = useProfile();
  const mutation = useUpdateProfile();
  const [method, setMethod] = useState<Method>("form");
  const [values, setValues] = useState<ProfileFormValues>(EMPTY_PROFILE_FORM);
  const [paste, setPaste] = useState("");
  const [issues, setIssues] = useState<readonly ProfileIssue[]>([]);
  const [prefilled, setPrefilled] = useState(false);
  const methodGroupId = useId();
  const pasteId = useId();

  // Prefills the form from whatever the account already holds (T064's "back navigation ... preserves what was
  // entered") the first time the stored profile actually arrives, not on every render, or a user's own edits
  // would be clobbered by a stale refetch.
  useEffect(() => {
    if (!prefilled && existing.data !== undefined) {
      setValues(profileToForm(existing.data));
      setPrefilled(true);
    }
  }, [existing.data, prefilled]);

  function goToPreferences(): void {
    router.push(stepPath(locale, "preferences"));
  }

  function field<K extends keyof ProfileFormValues>(key: K, value: ProfileFormValues[K]): void {
    setValues((current) => ({ ...current, [key]: value }));
  }

  function submit(): void {
    if (method === "connect") {
      goToPreferences();
      return;
    }
    const result = method === "paste" ? parseProfilePaste(paste) : profileFromForm(values);
    if (!result.ok) {
      setIssues(result.issues);
      return;
    }
    setIssues([]);
    const toSave: Profile = method === "paste" ? result.profile : mergeFormProfile(existing.data, result.profile);
    mutation.mutate(toSave, { onSuccess: goToPreferences });
  }

  return (
    <form
      onSubmit={(event) => {
        event.preventDefault();
        submit();
      }}
      className="flex flex-col gap-6"
    >
      <StepIntro title={t(locale, "onboarding", "profile.heading")} lead={t(locale, "onboarding", "profile.lead")} />
      <MethodPicker
        locale={locale}
        groupId={methodGroupId}
        method={method}
        onChange={(next) => {
          setMethod(next);
          setIssues([]);
        }}
      />

      {method === "form" && (
        <FormCard className="flex flex-col gap-4">
          <h2 className={CARD_HEADING}>{t(locale, "onboarding", "profile.cardHeading")}</h2>
          <IdentityFields locale={locale} values={values} field={field} />
          <SkillFields locale={locale} values={values} field={field} />
        </FormCard>
      )}
      {method === "paste" && <PastePanel locale={locale} id={pasteId} value={paste} onChange={setPaste} />}
      {method === "connect" && <ConnectPanel locale={locale} />}

      <IssueList locale={locale} title={t(locale, "onboarding", "profile.issuesTitle")} issues={issues} />
      {mutation.isError && <SubmitError>{t(locale, "onboarding", "profile.submitError")}</SubmitError>}

      <StepActions>
        <ButtonLink tone="secondary" href={todayPath(locale)} data-testid="profile-skip">
          {t(locale, "onboarding", "profile.skip")}
        </ButtonLink>
        <PrimaryButton type="submit" disabled={mutation.isPending} data-testid="profile-submit">
          {mutation.isPending
            ? t(locale, "onboarding", "profile.submitting")
            : t(locale, "onboarding", "profile.submit")}
        </PrimaryButton>
      </StepActions>
    </form>
  );
}
