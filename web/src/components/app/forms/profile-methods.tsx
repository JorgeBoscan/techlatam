"use client";

import type { ReactElement, ReactNode } from "react";

import { CheckIcon, MethodIcon } from "@/components/shell/icons";
import { cn } from "@/components/ui/cn";
import { Field } from "@/components/ui/field";
import { Textarea } from "@/components/ui/textarea";
import { t } from "@/i18n/dictionaries";
import { type Locale, localePath } from "@/i18n/locales";

import { ButtonLink, CARD_HEADING, FormCard } from "./form-kit";
import { MAX_PASTE_CHARS } from "./profile-document";
import { PromptBox } from "./prompt-box";

// The ways to build a profile, shared by onboarding step 1 and the Profile page (v0-31, maintainer: Profile takes
// onboarding's method tabs and cards; one component, never a copy).

export type ProfileMethod = "form" | "paste" | "connect" | "upload";

const METHODS = [
  { id: "form", title: "methodForm", short: "methodFormShort", hint: "methodFormHint" },
  { id: "paste", title: "methodPaste", short: "methodPasteShort", hint: "methodPasteHint" },
  { id: "connect", title: "methodConnect", short: "methodConnectShort", hint: "methodConnectHint" },
  { id: "upload", title: "methodUpload", short: "methodUploadShort", hint: "methodUploadHint" },
] as const;

/** The method a `?method=` value names, or the default (the short form); the CV upload is not selectable yet. */
export function parseMethod(raw: string | null): ProfileMethod {
  return raw === "paste" || raw === "connect" ? raw : "form";
}

interface MethodPickerProps {
  locale: Locale;
  groupId: string;
  method: ProfileMethod;
  onChange: (method: ProfileMethod) => void;
  /** The Profile page: the CV upload is the AI run's (F12), so its card is a live choice. Onboarding keeps it dimmed. */
  uploadEnabled?: boolean;
}

/**
 * The four method cards (maintainer, 2026-12-06, overriding `Onboarding.dc.html`'s radio cards): one row of four
 * (2×2 under 1000 px, stacked under 600 px), each card a 36 px icon tile and the title. The whole card is the radio:
 * the real input is visually hidden but keeps the keyboard and screen readers, and the card shows its focus. The
 * selected card has a 2 px accent border, the accent-soft fill, an accent icon tile and a check circle; its
 * description shows in one line under the row (aria-live). The CV upload is the AI run's (F12): on the Profile page it is a live choice; onboarding keeps it dashed, dimmed,
 * disabled, with a "Coming soon" chip.
 */
export function MethodPicker({
  locale,
  groupId,
  method,
  onChange,
  uploadEnabled = false,
}: Readonly<MethodPickerProps>): ReactElement {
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
            uploadEnabled={uploadEnabled}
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
  onChange: (method: ProfileMethod) => void;
  uploadEnabled: boolean;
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
  uploadEnabled,
}: Readonly<MethodCardProps>): ReactElement {
  const disabled = candidate.id === "upload" && !uploadEnabled;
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
  /** What follows the field inside the card: the Profile page's issues and "Use this profile" (v0-31). */
  children?: ReactNode;
}

/**
 * The JSON-paste twin of the form (T065): a `profile.v1` document, checked client-side for convenience only. The prompt
 * box above it gives the user the prompt that writes that document (v0-29).
 */
export function PastePanel({ locale, id, value, onChange, children }: Readonly<PastePanelProps>): ReactElement {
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
        {children}
      </FormCard>
    </>
  );
}

/** The Profile page's "Upload CV" card (Profile.dc.html:46): the upload is the monthly AI run's, so it points there. */
export function UploadLinkCard({ locale }: Readonly<{ locale: Locale }>): ReactElement {
  return (
    <FormCard className="flex flex-col items-start gap-4">
      <h2 className={CARD_HEADING}>{t(locale, "ai-run", "entry.profileHeading")}</h2>
      <p className="m-0 text-sm leading-[1.6] text-muted">{t(locale, "ai-run", "entry.profileBody")}</p>
      <ButtonLink tone="primary" href={`${localePath(locale)}/ai-run`} data-testid="profile-upload-link">
        {t(locale, "ai-run", "entry.profileLink")}
      </ButtonLink>
    </FormCard>
  );
}

/** The Profile page's "Connect your AI assistant" card: the assistant builds the profile elsewhere, so it points to where it is connected (onboarding step 1 has the inline panel instead). */
export function ConnectLinkCard({ locale }: Readonly<{ locale: Locale }>): ReactElement {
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
