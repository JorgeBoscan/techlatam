"use client";

import { useRouter } from "next/navigation";
import type { ReactElement } from "react";
import { useEffect, useId, useState } from "react";

import { CheckIcon, MethodIcon } from "@/components/shell/icons";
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
  CARD_HEADING,
  FormCard,
  IssueList,
  PrimaryButton,
  refusedFields,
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
import { PromptBox } from "./prompt-box";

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
  { id: "form", title: "methodForm", short: "methodFormShort", hint: "methodFormHint" },
  { id: "paste", title: "methodPaste", short: "methodPasteShort", hint: "methodPasteHint" },
  { id: "connect", title: "methodConnect", short: "methodConnectShort", hint: "methodConnectHint" },
  { id: "upload", title: "methodUpload", short: "methodUploadShort", hint: "methodUploadHint" },
] as const;

interface MethodPickerProps {
  locale: Locale;
  groupId: string;
  method: Method;
  onChange: (method: Method) => void;
}

/**
 * The four method cards (maintainer, 2026-12-06, overriding `Onboarding.dc.html`'s radio cards): one row of four
 * (2×2 under 1000 px, stacked under 600 px), each card a 36 px icon tile and the title. The whole card is the radio:
 * the real input is visually hidden but keeps the keyboard and screen readers, and the card shows its focus. The
 * selected card has a 2 px accent border, the accent-soft fill, an accent icon tile and a check circle; its
 * description shows in one line under the row (aria-live). The CV upload is F12, after v0: dashed, dimmed, disabled,
 * with a "Coming soon" chip.
 */
function MethodPicker({ locale, groupId, method, onChange }: Readonly<MethodPickerProps>): ReactElement {
  const selected = METHODS.find((m) => m.id === method) ?? METHODS[0];
  const detailId = `${groupId}-detail`;
  return (
    <fieldset className="m-0 border-none p-0">
      <legend className="sr-only">{t(locale, "onboarding", "profile.methodLabel")}</legend>
      <div className={METHOD_GRID}>
        {METHODS.map((candidate) => (
          <MethodCard
            key={candidate.id}
            locale={locale}
            groupId={groupId}
            candidate={candidate}
            checked={method === candidate.id}
            detailId={detailId}
            onChange={onChange}
          />
        ))}
      </div>
      <p id={detailId} aria-live="polite" className="mt-2.5 mb-0 rounded-xl bg-chip px-4 py-3.5 text-[15px] text-text">
        <b className="font-semibold">{t(locale, "onboarding", `profile.${selected.title}`)}:</b>{" "}
        {t(locale, "onboarding", `profile.${selected.hint}`)}
      </p>
    </fieldset>
  );
}

interface MethodCardProps {
  locale: Locale;
  groupId: string;
  candidate: (typeof METHODS)[number];
  checked: boolean;
  detailId: string;
  onChange: (method: Method) => void;
}

/** The method cards' grid: stacked on phones, 2×2 from 601 to 999 px, one row of four from 1000 px. */
const METHOD_GRID = "grid grid-cols-1 gap-2.5 min-[601px]:grid-cols-2 min-[1000px]:grid-cols-4";

/**
 * A compact one-line card (maintainer, 2026-12-06): padding 8 / 12, a 28 px icon tile, a 15 px title on one line, a
 * 10 px gap, the 18 px check centred on the right; at least 44 px tall, the touch target. The selected card's 2 px
 * border takes 1 px from each padding, so nothing moves when the selection does.
 */
function methodCardClasses(checked: boolean, disabled: boolean): string {
  return cn(
    "relative flex min-h-11 items-center gap-2.5 rounded-xl has-[:focus-visible]:outline-2",
    "has-[:focus-visible]:outline-offset-[3px] has-[:focus-visible]:outline-accent-text",
    checked
      ? "border-2 border-accent bg-accent-soft py-[7px] pr-[39px] pl-[11px]"
      : "border border-border py-2 pr-10 pl-3",
    disabled ? "border-dashed bg-bg" : "cursor-pointer",
    !checked && !disabled && "bg-surface hover:border-muted",
  );
}

function MethodCard({
  locale,
  groupId,
  candidate,
  checked,
  detailId,
  onChange,
}: Readonly<MethodCardProps>): ReactElement {
  const disabled = candidate.id === "upload";
  return (
    <label className={methodCardClasses(checked, disabled)}>
      <input
        type="radio"
        name={groupId}
        checked={checked}
        disabled={disabled}
        aria-labelledby={`${groupId}-${candidate.id}-title`}
        aria-describedby={detailId}
        onChange={() => {
          onChange(candidate.id);
        }}
        className={cn(
          "absolute inset-0 m-0 size-full appearance-none opacity-0",
          disabled ? "cursor-not-allowed" : "cursor-pointer",
        )}
      />
      <span
        className={cn(
          "grid size-7 shrink-0 place-items-center rounded-lg [&>svg]:size-4",
          checked ? "bg-accent text-on-accent" : "bg-chip text-muted",
        )}
      >
        <MethodIcon name={candidate.id} />
      </span>
      <span
        id={`${groupId}-${candidate.id}-title`}
        className={cn("min-w-0 truncate text-[15px] leading-5 font-semibold text-text", disabled && "opacity-60")}
      >
        {t(locale, "onboarding", `profile.${candidate.short}`)}
      </span>
      {checked && (
        <span className="absolute top-1/2 right-3 -mt-[9px] grid size-[18px] place-items-center rounded-full bg-accent text-on-accent">
          <CheckIcon className="size-[11px]" />
        </span>
      )}
      {disabled && (
        <span className="absolute -top-[9px] right-3 rounded-full border border-border bg-chip px-2 text-[11px] leading-4 font-semibold whitespace-nowrap text-muted">
          {t(locale, "onboarding", "profile.methodSoon")}
        </span>
      )}
    </label>
  );
}

interface PastePanelProps {
  locale: Locale;
  id: string;
  value: string;
  onChange: (next: string) => void;
}

/**
 * The JSON-paste twin of the form (T065): a `profile.v1` document, checked client-side for convenience only. The prompt
 * box above it gives the user the prompt that writes that document (v0-29).
 */
function PastePanel({ locale, id, value, onChange }: Readonly<PastePanelProps>): ReactElement {
  return (
    <>
      <PromptBox locale={locale} />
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
    </>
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
/**
 * A failed save. A 422 `invalid_profile` names the refused fields in the same list the paste's own check uses; any
 * other failure keeps the generic "try again".
 */
function SaveError({ locale, error }: Readonly<{ locale: Locale; error: Error | null }>): ReactElement | null {
  if (error === null) return null;
  const issues = refusedFields(error);
  if (issues !== undefined) {
    return <IssueList locale={locale} title={t(locale, "onboarding", "profile.issuesTitle")} issues={issues} />;
  }
  return <SubmitError>{t(locale, "onboarding", "profile.submitError")}</SubmitError>;
}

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
      <SaveError locale={locale} error={mutation.error} />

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
