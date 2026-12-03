"use client";

import type { ClipboardEvent, KeyboardEvent, ReactElement } from "react";
import { useId, useState } from "react";

import { cn } from "./cn";

/**
 * Splits pasted text on commas. Decision (recorded for the handover note
 * too): a comma is always the delimiter, so a tag value can never
 * contain one — not even via paste. The four fields this component
 * serves (job titles, languages, domains, exclusions) do not need
 * commas inside a single value, and a delimiter that sometimes is and
 * sometimes isn't one is worse than a value type that simply excludes
 * it. Per F9's own example, pasting `"go, rust, elixir"` adds all three
 * values even without a trailing comma — paste always commits every
 * segment (unlike typing, where the segment after the last comma is
 * still being composed and stays in the input).
 */
function splitPastedText(text: string): string[] {
  return text
    .split(",")
    .map((part) => part.trim())
    .filter((part) => part.length > 0);
}

interface TagInputStateOptions {
  value: string[];
  onChange: (next: string[]) => void;
  maxItems: number;
  maxLength: number;
  duplicateMessage: (value: string) => string;
  capMessage: (max: number) => string;
  lengthMessage: (max: number) => string;
}

interface TagInputState {
  draft: string;
  feedback: string | null;
  removeAt: (index: number) => void;
  handleDraftChange: (next: string) => void;
  handleKeyDown: (event: KeyboardEvent<HTMLInputElement>) => void;
  handlePaste: (event: ClipboardEvent<HTMLInputElement>) => void;
}

/**
 * Tries to add one raw value to `current`, as a pure function of the list
 * it is adding to. Folding this over every pasted segment (rather than
 * calling a stateful `add` once per segment) avoids reading a stale
 * `value` prop between additions in the same event — the bug that would
 * otherwise drop all but the last value pasted in one go.
 */
function tryAdd(
  current: string[],
  raw: string,
  limits: Pick<TagInputStateOptions, "maxItems" | "maxLength" | "duplicateMessage" | "capMessage" | "lengthMessage">,
): { next: string[]; feedback: string | null } {
  const untrimmed = raw.trim();
  const wasTruncated = untrimmed.length > limits.maxLength;
  const trimmed = untrimmed.slice(0, limits.maxLength);
  if (trimmed.length === 0) {
    return { next: current, feedback: null };
  }
  if (current.length >= limits.maxItems) {
    return { next: current, feedback: limits.capMessage(limits.maxItems) };
  }
  if (current.includes(trimmed)) {
    return { next: current, feedback: limits.duplicateMessage(trimmed) };
  }
  return {
    next: [...current, trimmed],
    feedback: wasTruncated ? limits.lengthMessage(limits.maxLength) : null,
  };
}

function useTagInputState(options: TagInputStateOptions): TagInputState {
  const { value, onChange, maxItems, maxLength, duplicateMessage, capMessage, lengthMessage } = options;
  const [draft, setDraft] = useState("");
  const [feedback, setFeedback] = useState<string | null>(null);

  function addAll(raws: string[]): void {
    let current = value;
    let lastFeedback: string | null = null;
    for (const raw of raws) {
      const result = tryAdd(current, raw, { maxItems, maxLength, duplicateMessage, capMessage, lengthMessage });
      current = result.next;
      lastFeedback = result.feedback ?? lastFeedback;
    }
    setFeedback(lastFeedback);
    if (current !== value) {
      onChange(current);
    }
  }

  function removeAt(index: number): void {
    setFeedback(null);
    onChange(value.filter((_, i) => i !== index));
  }

  function handleKeyDown(event: KeyboardEvent<HTMLInputElement>): void {
    // Guard IME composition (Japanese/Chinese input): a composing Enter
    // confirms a candidate, it must not add a tag.
    if (event.nativeEvent.isComposing) {
      return;
    }
    if (event.key === "Enter" || event.key === ",") {
      event.preventDefault();
      addAll([draft]);
      setDraft("");
    } else if (event.key === "Backspace" && draft.length === 0 && value.length > 0) {
      removeAt(value.length - 1);
    }
  }

  function handlePaste(event: ClipboardEvent<HTMLInputElement>): void {
    const text = event.clipboardData.getData("text");
    if (!text.includes(",")) {
      return;
    }
    event.preventDefault();
    addAll(splitPastedText(draft + text));
    setDraft("");
  }

  return { draft, feedback, removeAt, handleDraftChange: setDraft, handleKeyDown, handlePaste };
}

interface TagListProps {
  value: string[];
  removeLabel: (value: string) => string;
  onRemove: (index: number) => void;
}

/** The added values, each with its own keyboard-reachable remove control. */
function TagList({ value, removeLabel, onRemove }: Readonly<TagListProps>): ReactElement {
  return (
    <ul aria-live="polite" className="flex flex-wrap gap-2 empty:hidden">
      {value.map((tag, index) => (
        <li
          key={tag}
          className="flex items-center gap-1 rounded-full border border-border bg-chip pl-3 text-sm text-text"
        >
          <span className="max-w-40 truncate" title={tag}>
            {tag}
          </span>
          <button
            type="button"
            onClick={() => {
              onRemove(index);
            }}
            aria-label={removeLabel(tag)}
            className="inline-flex min-h-11 min-w-11 items-center justify-center rounded-full text-muted hover:text-text"
          >
            <svg
              aria-hidden="true"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              strokeWidth={2}
              strokeLinecap="round"
              className="size-3"
            >
              <path d="M6 6 18 18M18 6 6 18" />
            </svg>
          </button>
        </li>
      ))}
    </ul>
  );
}

interface TagInputMessagesProps {
  feedback: string | null;
  feedbackId: string;
  description?: string | undefined;
  descriptionId: string | undefined;
  error?: string | undefined;
  errorId: string | undefined;
}

/** Cap/duplicate feedback, the description and the error, in that stable order. */
function TagInputMessages({
  feedback,
  feedbackId,
  description,
  descriptionId,
  error,
  errorId,
}: Readonly<TagInputMessagesProps>): ReactElement {
  return (
    <>
      <p id={feedbackId} role="status" aria-live="polite" className="text-sm text-danger empty:hidden">
        {feedback}
      </p>
      {description && (
        <p id={descriptionId} className="text-sm text-muted">
          {description}
        </p>
      )}
      {error && (
        <p id={errorId} role="alert" className="text-sm text-danger">
          {error}
        </p>
      )}
    </>
  );
}

interface TagInputProps {
  id?: string | undefined;
  label: string;
  description?: string | undefined;
  error?: string | undefined;
  value: string[];
  onChange: (next: string[]) => void;
  placeholder?: string | undefined;
  /** Maximum number of values; further adds are rejected with `capMessage`. */
  maxItems?: number | undefined;
  /** Maximum length of one value; longer pastes/typed values are trimmed to this. */
  maxLength?: number | undefined;
  /** `(value) => "Remove {value}"` — the accessible name of each tag's remove control. */
  removeLabel: (value: string) => string;
  /** `(value) => '"{value}" is already added.'` */
  duplicateMessage: (value: string) => string;
  /** `(max) => "You can add up to {max} values."` */
  capMessage: (max: number) => string;
  /** `(max) => "Values are limited to {max} characters."` — shown when a value is truncated to fit. */
  lengthMessage: (max: number) => string;
}

/**
 * The tag input (FR-050, F9): "the user presses Enter or types a comma
 * to add each value, and each value can be removed on its own." Built
 * on a plain labelled text input plus a list of tags, not on `Field`
 * directly, because the list of tags sits between the label and the
 * description/error — `Field`'s single-child slot does not fit that
 * shape, so this component owns its own label/description/error wiring
 * the same way `Field` does.
 */
export function TagInput({
  id,
  label,
  description,
  error,
  value,
  onChange,
  placeholder,
  maxItems = 20,
  maxLength = 60,
  removeLabel,
  duplicateMessage,
  capMessage,
  lengthMessage,
}: Readonly<TagInputProps>): ReactElement {
  const autoId = useId();
  const inputId = id ?? autoId;
  const descriptionId = description ? `${inputId}-description` : undefined;
  const errorId = error ? `${inputId}-error` : undefined;
  const feedbackId = `${inputId}-feedback`;
  // Stable order: feedback first (it is the most transient and time-sensitive),
  // then description, then error — matching FieldMessages' description-before-error rule.
  const describedBy = [feedbackId, descriptionId, errorId].filter(Boolean).join(" ") || undefined;
  const { draft, feedback, removeAt, handleDraftChange, handleKeyDown, handlePaste } = useTagInputState({
    value,
    onChange,
    maxItems,
    maxLength,
    duplicateMessage,
    capMessage,
    lengthMessage,
  });

  return (
    <div className="flex flex-col gap-1.5">
      <label htmlFor={inputId} className="text-sm font-medium text-text">
        {label}
      </label>
      <TagList value={value} removeLabel={removeLabel} onRemove={removeAt} />
      <input
        id={inputId}
        type="text"
        value={draft}
        placeholder={placeholder}
        onChange={(event) => {
          handleDraftChange(event.target.value);
        }}
        onKeyDown={handleKeyDown}
        onPaste={handlePaste}
        aria-describedby={describedBy}
        aria-invalid={Boolean(error) || undefined}
        className={cn(
          "min-h-11 w-full rounded-[8px] border border-border bg-surface px-3 py-2 text-sm text-text",
          "placeholder:text-muted focus-visible:outline-2 focus-visible:outline-accent",
        )}
      />
      <TagInputMessages
        feedback={feedback}
        feedbackId={feedbackId}
        description={description}
        descriptionId={descriptionId}
        error={error}
        errorId={errorId}
      />
    </div>
  );
}
