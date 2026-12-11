"use client";

import type { DragEvent, ReactElement } from "react";
import { useId, useRef, useState } from "react";

import { FormCard } from "@/components/app/forms/form-kit";
import { CheckboxRow } from "@/components/app/list/filters/checkbox-group";
import { DIALOG_PRIMARY_BUTTON, PAGE_SECONDARY_BUTTON } from "@/components/ui/button-classes";
import { t } from "@/i18n/dictionaries";
import { type Locale, localePath } from "@/i18n/locales";
import type { AIRunState } from "@/lib/queries/ai-run";

import { joinNames } from "./ai-run-format";

const H2 = "m-0 font-display text-lg font-bold leading-[1.2] tracking-[-0.01em] text-text";
const MAX_BYTES = 5 * 1024 * 1024;
const ACCEPTED = /\.(pdf|docx|txt)$/i;

export type FileProblem = "tooBig" | "wrongType";

/** The browser-side check before upload; the server checks again (413 and 415). */
/** The browser's "Choose File" button drawn as the design's secondary page button (button-classes.ts SECONDARY, PAGE). */
const FILE_BUTTON =
  "file:mr-3 file:min-h-11 file:cursor-pointer file:rounded-lg file:border file:border-border file:bg-surface file:px-3.5 file:py-[9px] file:text-[14px] file:font-semibold file:text-text";

export function checkFile(file: File): FileProblem | undefined {
  if (file.size > MAX_BYTES) return "tooBig";
  return ACCEPTED.test(file.name) ? undefined : "wrongType";
}

/**
 * AIRun.dc.html:45. The card shows only until consent is current. The box is never ticked for the person: ticking it is
 * what records the consent (one consent per purpose, FR-020), and the approved sentence names who processes the CV.
 */
export function ConsentCard({
  locale,
  processor,
  pending,
  failed,
  onGrant,
}: Readonly<{
  locale: Locale;
  processor: AIRunState["processor"];
  pending: boolean;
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
          compact={false}
          label={t(locale, "ai-run", "consent.checkbox")}
          checked={pending}
          onChange={(checked) => {
            if (checked && !pending) onGrant();
          }}
        />
        {failed && (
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
  readonly onRun: (file: File | undefined) => void;
}

/** The dashed drop zone, a real file input behind its label, and what the person picked. */
function FilePicker({
  locale,
  file,
  onPick,
}: Readonly<{ locale: Locale; file: File | undefined; onPick: (file: File | undefined) => void }>): ReactElement {
  const id = useId();
  const input = useRef<HTMLInputElement>(null);
  const [problem, setProblem] = useState<FileProblem | undefined>();

  function accept(next: File | undefined): void {
    const found = next ? checkFile(next) : undefined;
    setProblem(found);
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

  return (
    <>
      <label
        htmlFor={id}
        onDragOver={(event) => {
          event.preventDefault();
        }}
        onDrop={onDrop}
        className="box-border flex cursor-pointer flex-col items-center gap-2 rounded-xl border-2 border-dashed border-border bg-panel p-8 max-[640px]:p-4"
      >
        <strong className="text-center text-text">{t(locale, "ai-run", "upload.drop")}</strong>
        <span className="text-[13px] text-muted">{t(locale, "ai-run", "upload.hint")}</span>
      </label>
      <input
        id={id}
        ref={input}
        type="file"
        accept=".pdf,.docx,.txt"
        aria-describedby={problem ? `${id}-problem` : undefined}
        aria-invalid={problem ? true : undefined}
        onChange={(event) => {
          accept(event.target.files?.item(0) ?? undefined);
        }}
        className={`min-h-11 max-w-full text-[length:inherit] text-text ${FILE_BUTTON}`}
      />
      {problem && (
        <p id={`${id}-problem`} role="alert" className="m-0 text-sm text-danger">
          {t(locale, "ai-run", `upload.${problem}`)}
        </p>
      )}
      {file && (
        <div className="flex flex-wrap items-center gap-2 text-sm text-text">
          <span className="min-w-0 break-words">{t(locale, "ai-run", "upload.chosen", { name: file.name })}</span>
          <button
            type="button"
            className={PAGE_SECONDARY_BUTTON}
            onClick={() => {
              accept(undefined);
            }}
          >
            {t(locale, "ai-run", "upload.remove")}
          </button>
        </div>
      )}
    </>
  );
}

/**
 * AIRun.dc.html:46. The run button is disabled until consent (a state the render does not draw, approved in FR-021): it
 * uses the design system's own disabled look, says why, and a click while it is disabled does nothing.
 */
export function UploadCard({ locale, consentGiven, busy, error, onRun }: Readonly<UploadProps>): ReactElement {
  const [file, setFile] = useState<File | undefined>();
  const hint = useId();
  const blocked = !consentGiven || busy;
  return (
    <FormCard data-testid="ai-run-upload">
      <div className="flex flex-col gap-3">
        <h2 className={H2}>{t(locale, "ai-run", "upload.heading")}</h2>
        <FilePicker locale={locale} file={file} onPick={setFile} />
        <p className="m-0 text-[13px] leading-[1.6] text-muted">{t(locale, "ai-run", "upload.help")}</p>
        {error && (
          <p role="alert" className="m-0 text-sm text-danger">
            {t(locale, "ai-run", error === "other" ? "upload.error" : `upload.${error}`)}
          </p>
        )}
        <div className="flex flex-wrap items-center gap-3">
          <button
            type="button"
            className={DIALOG_PRIMARY_BUTTON}
            aria-disabled={blocked ? true : undefined}
            aria-describedby={consentGiven ? undefined : hint}
            onClick={() => {
              if (!blocked) onRun(file);
            }}
          >
            {t(locale, "ai-run", busy ? "upload.starting" : "upload.run")}
          </button>
          {!consentGiven && (
            <span id={hint} className="text-[13px] text-muted">
              {t(locale, "ai-run", "upload.needConsent")}
            </span>
          )}
        </div>
      </div>
    </FormCard>
  );
}
