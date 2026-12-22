"use client";

import type { DragEvent, ReactElement } from "react";
import { useEffect, useId, useRef, useState } from "react";

import { FormCard } from "@/components/app/forms/form-kit";
import { CheckboxRow } from "@/components/app/list/filters/checkbox-group";
import { DIALOG_PRIMARY_BUTTON, PAGE_SECONDARY_BUTTON } from "@/components/ui/button-classes";
import { t } from "@/i18n/dictionaries";
import { type Locale, localePath } from "@/i18n/locales";
import type { AIRunState } from "@/lib/queries/ai-run";

import { FOCUS_MARGIN, focusClear } from "./ai-run-focus";
import { dayOf, joinNames } from "./ai-run-format";

const H2 = "m-0 font-display text-lg font-bold leading-[1.2] tracking-[-0.01em] text-text";
const MAX_BYTES = 5 * 1024 * 1024;
const ACCEPTED = /\.(pdf|docx|txt)$/i;

export type FileProblem = "tooBig" | "wrongType";

/** The browser-side check before upload; the server checks again (413 and 415). */
export function checkFile(file: File): FileProblem | undefined {
  if (file.size > MAX_BYTES) return "tooBig";
  return ACCEPTED.test(file.name) ? undefined : "wrongType";
}

/**
 * AIRun.dc.html:45. Before consent it is the form: the box is never ticked for the person, because ticking it is what
 * records the consent (one consent per purpose, FR-020), and the approved sentence names who processes the CV. Once
 * consent is current the card stays where a run can start, with the box ticked and disabled and the date of the
 * consent (maintainer-approved change, 2026-12-11); withdrawing is in Settings. The disabled row is the render's 36 px
 * row: the 44 px touch target is only for the box while it can still be ticked.
 */
export function ConsentCard({
  locale,
  processor,
  pending,
  given,
  grantedAt,
  failed,
  onGrant,
}: Readonly<{
  locale: Locale;
  processor: AIRunState["processor"];
  pending: boolean;
  given: boolean;
  grantedAt: string | undefined;
  failed: boolean;
  onGrant: () => void;
}>): ReactElement {
  const names = processor.hosts.map((host) => host.name);
  const hosts = names.length > 0 ? joinNames(locale, names) : t(locale, "ai-run", "consent.hostsFallback");
  return (
    <FormCard data-testid="ai-run-consent">
      <div className="flex flex-col gap-3">
        <h2 className={H2}>{t(locale, "ai-run", "consent.heading")}</h2>
        <p className="m-0 text-sm leading-[1.6] text-muted">{t(locale, "ai-run", "consent.body", { hosts })}</p>
        <CheckboxRow
          compact={given}
          label={t(locale, "ai-run", "consent.checkbox")}
          checked={pending || given}
          disabled={given}
          onChange={(checked) => {
            if (checked && !pending && !given) onGrant();
          }}
        />
        {given && (
          <p className="m-0 text-[13px] leading-[1.6] text-muted">
            {grantedAt
              ? t(locale, "ai-run", "consent.given", { date: dayOf(locale, grantedAt) })
              : t(locale, "ai-run", "consent.givenNoDate")}
          </p>
        )}
        {failed && !given && (
          <p role="alert" className="m-0 text-sm text-danger">
            {t(locale, "ai-run", "consent.error")}
          </p>
        )}
        <a
          href={`${localePath(locale)}/privacy`}
          className="relative w-fit text-sm text-accent-text after:absolute after:inset-x-0 after:-inset-y-3 after:content-['']"
        >
          {t(locale, "ai-run", "consent.policy")}
        </a>
      </div>
    </FormCard>
  );
}

interface UploadProps {
  readonly locale: Locale;
  readonly consentGiven: boolean;
  readonly busy: boolean;
  readonly error: FileProblem | "other" | undefined;
  /** The run is blocked until a file is chosen (an empty profile has nothing to rank without one). */
  readonly fileRequired?: boolean;
  /** The chosen file lives above this card: it unmounts while the CV is read and must not lose the file on an error. */
  readonly file: File | undefined;
  readonly onFile: (file: File | undefined) => void;
  readonly onRun: (file: File | undefined) => void;
}

/** The chosen file: its name and the button that removes it, the one way to pick another (maintainer, 2026-12-11). */
function ChosenFile({
  locale,
  file,
  onRemove,
}: Readonly<{ locale: Locale; file: File; onRemove: () => void }>): ReactElement {
  return (
    <div className="flex flex-wrap items-center gap-3">
      <span data-testid="ai-run-file-name" className="min-w-0 break-words text-sm text-muted">
        {file.name}
      </span>
      <button type="button" className={PAGE_SECONDARY_BUTTON} onClick={onRemove}>
        {t(locale, "ai-run", "upload.remove")}
      </button>
    </div>
  );
}

/** The dashed zone that is the file input's label: a click, a drop, Enter or Space picks a file. Onboarding's (its own `labels`) shows the render's file icon. */
function DropZone({
  id,
  locale,
  onDrop,
  rejected,
  labels,
}: Readonly<{
  id: string;
  locale: Locale;
  onDrop: (event: DragEvent<HTMLLabelElement>) => void;
  rejected: boolean | undefined;
  labels: { drop: string; hint: string } | undefined;
}>): ReactElement {
  return (
    <label
      htmlFor={id}
      onDragOver={(event) => {
        event.preventDefault();
      }}
      onDrop={onDrop}
      className={`box-border flex cursor-pointer flex-col items-center gap-2 rounded-xl border-2 border-dashed bg-panel p-8 peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-accent-text max-[640px]:p-4 ${rejected ? "border-danger" : "border-border"}`}
    >
      {labels && (
        <svg
          aria-hidden="true"
          width="22"
          height="22"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          strokeWidth="2"
          strokeLinecap="round"
          strokeLinejoin="round"
          className="text-accent-text"
        >
          <path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8z" />
          <path d="M14 3v5h5" />
        </svg>
      )}
      <strong className="text-center text-text">{labels?.drop ?? t(locale, "ai-run", "upload.drop")}</strong>
      <span className="text-[13px] text-muted">{labels?.hint ?? t(locale, "ai-run", "upload.hint")}</span>
    </label>
  );
}

/**
 * What picking a file does: the browser-side check, the input kept in step with the choice, a dropped file put into the
 * input, and focus back on the empty control after "Remove file".
 */
function useFilePick(
  file: File | undefined,
  onPick: (file: File | undefined) => void,
  onReject: ((file: File, problem: FileProblem) => void) | undefined,
) {
  const input = useRef<HTMLInputElement>(null);
  const [problem, setProblem] = useState<FileProblem | undefined>();
  const refocus = useRef(false);

  useEffect(() => {
    // After "Remove file" the button is gone: focus goes to the new, empty control, so the keyboard user is not lost.
    if (!file && refocus.current) input.current?.focus();
    refocus.current = false;
  }, [file]);

  function accept(next: File | undefined): void {
    const found = next ? checkFile(next) : undefined;
    setProblem(found);
    if (found && next) onReject?.(next, found);
    if (found || !next) {
      if (input.current) input.current.value = "";
      onPick(undefined);
      return;
    }
    onPick(next);
  }

  function onDrop(event: DragEvent<HTMLLabelElement>): void {
    event.preventDefault();
    const dropped = event.dataTransfer.files.item(0) ?? undefined;
    if (dropped && input.current) {
      const transfer = new DataTransfer();
      transfer.items.add(dropped);
      input.current.files = transfer.files;
    }
    accept(dropped);
  }

  return { input, problem, refocus, accept, onDrop };
}

/**
 * The dashed drop zone is the file control: the real input (sr-only, never display:none) sits behind it as its label,
 * so a click, a drop, Enter or Space all pick a file, and the zone shows the focus ring. Once a file is chosen the zone
 * goes with its input, and only the name and "Remove file" stay, so no hidden control can take focus.
 */
export function FilePicker({
  locale,
  file,
  onPick,
  labels,
  rejected,
  onReject,
}: Readonly<{
  locale: Locale;
  file: File | undefined;
  onPick: (file: File | undefined) => void;
  /** The drop zone's two lines, where a page words them itself (onboarding's CV card); the AI run page's by default. */
  labels?: { drop: string; hint: string };
  /** The drop zone's border is the danger colour (onboarding's bad-file state). */
  rejected?: boolean;
  /** A file the browser refuses (type, size): handed to the caller, which then shows the message itself. */
  onReject?: (file: File, problem: FileProblem) => void;
}>): ReactElement {
  const id = useId();
  const { input, problem, refocus, accept, onDrop } = useFilePick(file, onPick, onReject);

  const describedBy = problem && !onReject ? `${id}-problem` : undefined;
  return (
    <>
      {file ? (
        <ChosenFile
          locale={locale}
          file={file}
          onRemove={() => {
            refocus.current = true;
            accept(undefined);
          }}
        />
      ) : (
        <>
          <input
            id={id}
            ref={input}
            type="file"
            accept=".pdf,.docx,.txt"
            aria-describedby={describedBy}
            aria-invalid={describedBy || rejected ? true : undefined}
            onChange={(event) => {
              accept(event.target.files?.item(0) ?? undefined);
            }}
            className="peer sr-only"
          />
          <DropZone id={id} locale={locale} onDrop={onDrop} rejected={rejected} labels={labels} />
        </>
      )}
      {problem && !onReject && (
        <p id={describedBy} role="alert" className="m-0 text-sm text-danger">
          {t(locale, "ai-run", `upload.${problem}`)}
        </p>
      )}
    </>
  );
}

/** Why the run button is blocked, as the hint's key: consent first, then the file an empty profile needs. */
function blockedReason(
  consentGiven: boolean,
  needsFile: boolean,
): "upload.needConsent" | "upload.needFile" | undefined {
  if (!consentGiven) return "upload.needConsent";
  return needsFile ? "upload.needFile" : undefined;
}

/**
 * AIRun.dc.html:46. The run button is disabled until consent (a state the render does not draw, approved in FR-021): it
 * uses the design system's own disabled look, says why, and a click while it is disabled does nothing.
 */
export function UploadCard({
  locale,
  consentGiven,
  busy,
  error,
  fileRequired,
  file,
  onFile,
  onRun,
}: Readonly<UploadProps>): ReactElement {
  const problem = useRef<HTMLParagraphElement>(null);
  const hint = useId();
  const why = blockedReason(consentGiven, fileRequired === true && !file);
  // A file the run needs is no longer "optional" and nothing offers to skip it: the "Required" strings say so.
  const required = fileRequired ? "Required" : "";
  const blocked = busy || why !== undefined;
  // An error after a run (the CV read failed): the card was unmounted while it ran, so focus goes to the message.
  useEffect(() => {
    if (error) focusClear(problem.current);
  }, [error]);
  return (
    <FormCard data-testid="ai-run-upload">
      <div className="flex flex-col gap-3">
        <h2 className={H2}>{t(locale, "ai-run", `upload.heading${required}`)}</h2>
        <FilePicker locale={locale} file={file} onPick={onFile} />
        <p className="m-0 text-[13px] leading-[1.6] text-muted">{t(locale, "ai-run", `upload.help${required}`)}</p>
        {error && (
          <p
            ref={problem}
            tabIndex={-1}
            role="alert"
            className={`${FOCUS_MARGIN} m-0 text-sm text-danger outline-none`}
          >
            {t(locale, "ai-run", error === "other" ? "upload.error" : `upload.${error}`)}
          </p>
        )}
        <div className="flex flex-wrap items-center gap-3">
          <button
            type="button"
            className={DIALOG_PRIMARY_BUTTON}
            aria-disabled={blocked ? true : undefined}
            aria-describedby={why ? hint : undefined}
            onClick={() => {
              if (!blocked) onRun(file);
            }}
          >
            {t(locale, "ai-run", busy ? "upload.starting" : "upload.run")}
          </button>
          {why && (
            <span id={hint} className="text-[13px] text-muted">
              {t(locale, "ai-run", why)}
            </span>
          )}
        </div>
      </div>
    </FormCard>
  );
}
