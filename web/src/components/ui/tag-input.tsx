"use client";

import type { ClipboardEvent, InputHTMLAttributes, KeyboardEvent, ReactElement, RefObject } from "react";
import { useEffect, useId, useRef, useState } from "react";

import { cn } from "./cn";
import { type TagSuggest, TagSuggestionList, useTagSuggestions } from "./tag-suggestions";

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
  /** `false` when values come only from suggestions: Enter and comma then add nothing typed, and pastes are not split. */
  freeText: boolean;
}

interface TagInputState {
  draft: string;
  feedback: string | null;
  removeAt: (index: number) => void;
  handleDraftChange: (next: string) => void;
  handleKeyDown: (event: KeyboardEvent<HTMLInputElement>) => void;
  handlePaste: (event: ClipboardEvent<HTMLInputElement>) => void;
  /** Adds one picked value and empties the draft. */
  pick: (raw: string) => void;
  say: (message: string | null) => void;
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
  const { value, onChange, maxItems, maxLength, duplicateMessage, capMessage, lengthMessage, freeText } = options;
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
    if (freeText && (event.key === "Enter" || event.key === ",")) {
      event.preventDefault();
      addAll([draft]);
      setDraft("");
    } else if (event.key === "Backspace" && draft.length === 0 && value.length > 0) {
      removeAt(value.length - 1);
    }
  }

  function handlePaste(event: ClipboardEvent<HTMLInputElement>): void {
    const text = event.clipboardData.getData("text");
    if (!freeText || !text.includes(",")) {
      return;
    }
    event.preventDefault();
    addAll(splitPastedText(draft + text));
    setDraft("");
  }

  function pick(raw: string): void {
    addAll([raw]);
    setDraft("");
  }

  return { draft, feedback, removeAt, handleDraftChange: setDraft, handleKeyDown, handlePaste, pick, say: setFeedback };
}

interface TagListProps {
  value: string[];
  removeLabel: (value: string) => string;
  onRemove: (index: number) => void;
}

/**
 * The added values, each with its own keyboard-reachable remove control. `display: contents`: the tags share
 * one wrapping row with the draft input, as in Onboarding.dc.html (`span` tags then `input#ob-titles`).
 */
function TagList({ value, removeLabel, onRemove }: Readonly<TagListProps>): ReactElement {
  return (
    <ul aria-live="polite" className="contents">
      {value.map((tag, index) => (
        <li
          key={tag}
          className={cn(
            "inline-flex items-center gap-1 rounded-full border border-border bg-panel py-[3px] pr-1 pl-2.5",
            "text-[13px] font-medium text-text",
          )}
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
            className={cn(
              // Drawn 22 x 22 (design) and built 44 x 44: the negative margin keeps the pill the design's size, the
              // button's own box (what a finger and the touch-target check measure) is 44.
              "-m-[11px] inline-flex size-11 cursor-pointer items-center justify-center rounded-full border-0",
              "bg-transparent p-0 text-muted hover:text-text",
              "focus-visible:outline-2 focus-visible:outline-accent-text",
            )}
          >
            <svg
              aria-hidden="true"
              width="12"
              height="12"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              strokeWidth={2.6}
              strokeLinecap="round"
            >
              <path d="M6 6l12 12M18 6L6 18" />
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
      <p id={feedbackId} role="status" aria-live="polite" className="m-0 text-[13px] text-danger empty:hidden">
        {feedback}
      </p>
      {description && (
        <p id={descriptionId} className="m-0 text-xs text-muted">
          {description}
        </p>
      )}
      {error && (
        <p id={errorId} role="alert" className="m-0 text-[13px] text-danger">
          {error}
        </p>
      )}
    </>
  );
}

/**
 * The removed tag's button is gone, and with it the focus (it would drop to <body>). Once the list has re-rendered,
 * focus the button that took its place (the next tag's), or the input when the last tag went.
 */
function useFocusAfterRemove(
  value: string[],
  removeAt: (index: number) => void,
): {
  boxRef: RefObject<HTMLDivElement | null>;
  inputRef: RefObject<HTMLInputElement | null>;
  removeAndRefocus: (index: number) => void;
} {
  const boxRef = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const focusIndex = useRef<number | null>(null);
  useEffect(() => {
    const index = focusIndex.current;
    focusIndex.current = null;
    if (index === null) return;
    const buttons = boxRef.current?.querySelectorAll<HTMLButtonElement>("ul button");
    (buttons?.item(index) ?? inputRef.current)?.focus();
  }, [value]);
  return {
    boxRef,
    inputRef,
    removeAndRefocus: (index) => {
      focusIndex.current = index;
      removeAt(index);
    },
  };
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
  /** Only values picked from these suggestions are added (an ARIA combobox); without it, typed values are added. */
  suggest?: TagSuggest | undefined;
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
/** The draft input's change and key handlers, and in suggesting mode its combobox attributes. */
function draftHandlers(
  state: Pick<TagInputState, "handleDraftChange" | "handleKeyDown" | "pick" | "say">,
  suggest: TagSuggest | undefined,
  suggestions: ReturnType<typeof useTagSuggestions>,
): Pick<InputHTMLAttributes<HTMLInputElement>, "onChange" | "onKeyDown"> {
  const noMatch = (): void => {
    state.say(suggest?.noMatchMessage ?? null);
  };
  return {
    onChange: (event) => {
      state.handleDraftChange(event.target.value);
      suggestions.reset();
      if (suggest) state.say(null);
    },
    onKeyDown: (event) => {
      if (!suggest || !suggestions.handleKey(event, state.pick, noMatch)) state.handleKeyDown(event);
    },
    ...(suggest && suggestions.inputProps),
  };
}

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
  suggest,
}: Readonly<TagInputProps>): ReactElement {
  const autoId = useId();
  const inputId = id ?? autoId;
  const descriptionId = description ? `${inputId}-description` : undefined;
  const errorId = error ? `${inputId}-error` : undefined;
  const feedbackId = `${inputId}-feedback`;
  // Stable order: feedback first (it is the most transient and time-sensitive),
  // then description, then error — matching FieldMessages' description-before-error rule.
  const describedBy = [feedbackId, descriptionId, errorId].filter(Boolean).join(" ") || undefined;
  const { draft, feedback, removeAt, handleDraftChange, handleKeyDown, handlePaste, pick, say } = useTagInputState({
    value,
    onChange,
    maxItems,
    maxLength,
    duplicateMessage,
    capMessage,
    lengthMessage,
    freeText: suggest === undefined,
  });
  const { boxRef, inputRef, removeAndRefocus } = useFocusAfterRemove(value, removeAt);
  const suggestions = useTagSuggestions(suggest, draft);

  return (
    <div className="flex min-w-0 flex-col gap-1.5">
      <label htmlFor={inputId} className="text-[13px] font-semibold text-text">
        {label}
      </label>
      <div className="relative">
        <div
          ref={boxRef}
          className={cn(
            "box-border flex min-h-[46px] flex-wrap items-center gap-1.5 rounded-[10px] border border-border bg-surface",
            "px-2 py-1.5 has-[input:focus-visible]:outline-2 has-[input:focus-visible]:outline-offset-2",
            "has-[input:focus-visible]:outline-accent-text",
            error && "border-danger",
          )}
        >
          <TagList value={value} removeLabel={removeLabel} onRemove={removeAndRefocus} />
          <input
            ref={inputRef}
            id={inputId}
            type="text"
            value={draft}
            placeholder={placeholder}
            {...draftHandlers({ handleDraftChange, handleKeyDown, pick, say }, suggest, suggestions)}
            onPaste={handlePaste}
            aria-describedby={describedBy}
            aria-invalid={Boolean(error) || undefined}
            className={cn(
              // 44 px high for the touch-target rule; the -7 px margins leave 30 px in the layout, so a one-row box is
              // 30 + 12 padding + 2 border = 44, lifted to the design's 46 by the box's min height.
              "-my-[7px] min-h-11 min-w-[120px] flex-[1_1_140px] border-0 bg-transparent px-1 text-sm text-text outline-none",
              "placeholder:text-muted",
            )}
          />
        </div>
        {suggest && <TagSuggestionList suggestions={suggestions} label={suggest.listLabel} onPick={pick} />}
      </div>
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
