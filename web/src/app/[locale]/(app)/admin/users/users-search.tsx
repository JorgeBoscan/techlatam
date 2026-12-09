"use client";

import { type KeyboardEvent, type ReactElement, useEffect, useId, useState } from "react";

import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { t, tPlural } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { SUGGEST_MIN_CHARS, useAdminUserSuggestions } from "@/lib/queries/admin";

/** Quiet time after the last keystroke before the suggestions are asked for: each request is audited and rate limited. */
export const SUGGEST_DEBOUNCE_MS = 250;

export const SEARCH_INPUT_ID = "admin-users-search";

function useDebounced(value: string, delayMs: number): string {
  const [debounced, setDebounced] = useState(value);
  useEffect(() => {
    const timer = setTimeout(() => {
      setDebounced(value);
    }, delayMs);
    return () => {
      clearTimeout(timer);
    };
  }, [value, delayMs]);
  return debounced;
}

interface Suggestion {
  readonly id: string;
  readonly email: string;
}

/**
 * The newest suggestions the server gave. A 429 (or any error) leaves them as they were instead of emptying the list,
 * and a prefix too short to ask for hides them.
 */
function useShownSuggestions(prefix: string): readonly Suggestion[] {
  const query = useAdminUserSuggestions(prefix);
  const [shown, setShown] = useState<readonly Suggestion[]>([]);
  useEffect(() => {
    if (query.data) setShown(query.data.items);
  }, [query.data]);
  return shown;
}

/** The option the arrow keys land on: Down past the last wraps to the first, Up from the field or the first to the last. */
function nextActive(current: number, count: number, step: 1 | -1): number {
  if (count === 0) return -1;
  if (step === 1) return (current + 1) % count;
  return current <= 0 ? count - 1 : current - 1;
}

/** The suggestion list: the menus' own look (`surface`, `line` border, radius 14, menu shadow), 44 px options. */
function SuggestionList({
  locale,
  id,
  items,
  active,
  optionId,
  onPick,
}: {
  readonly locale: Locale;
  readonly id: string;
  readonly items: readonly Suggestion[];
  readonly active: number;
  readonly optionId: (index: number) => string;
  readonly onPick: (item: Suggestion) => void;
}): ReactElement {
  return (
    <>
      <div role="status" className="sr-only">
        {items.length > 0 ? tPlural(locale, "admin", "users.suggestionsCount", items.length) : ""}
      </div>
      <ul
        id={id}
        role="listbox"
        aria-label={t(locale, "admin", "users.suggestions")}
        hidden={items.length === 0}
        className="absolute top-full left-0 z-30 m-0 mt-1.5 box-border w-full min-w-[260px] list-none rounded-[14px] border border-border bg-surface p-1.5 shadow-menu"
      >
        {items.map((item, index) => (
          <li
            key={item.id}
            id={optionId(index)}
            role="option"
            aria-selected={index === active}
            onMouseDown={(event) => {
              event.preventDefault(); // keep focus in the field, so blur does not close the list before the click
            }}
            onClick={() => {
              onPick(item);
            }}
            className={`flex min-h-11 cursor-pointer items-center rounded-[10px] px-3 text-[15px] font-medium break-all text-text ${
              index === active ? "bg-chip" : ""
            }`}
          >
            {item.email}
          </li>
        ))}
      </ul>
    </>
  );
}

/**
 * AdminUsers.dc.html `input#q` (label above, 13 / 600): an ARIA combobox over the email suggestions. Arrow keys move
 * through the options (`aria-activedescendant`, focus stays in the field), Enter picks the highlighted one or applies
 * what was typed, Escape closes the list. Picking filters the table to that email through `onApply`.
 */
export function UserSearch({
  locale,
  onApply,
}: {
  readonly locale: Locale;
  readonly onApply: (email: string) => void;
}): ReactElement {
  const listboxId = useId();
  const [text, setText] = useState("");
  const [open, setOpen] = useState(false);
  const [active, setActive] = useState(-1);
  const shown = useShownSuggestions(useDebounced(text, SUGGEST_DEBOUNCE_MS));
  const items = text.trim().length >= SUGGEST_MIN_CHARS ? shown : [];
  const expanded = open && items.length > 0;
  const optionId = (index: number): string => `${listboxId}-option-${String(index)}`;

  function pick(item: Suggestion): void {
    setText(item.email);
    setOpen(false);
    setActive(-1);
    onApply(item.email);
  }

  function onKeyDown(event: KeyboardEvent<HTMLInputElement>): void {
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      setOpen(true);
      setActive((current) => nextActive(current, items.length, event.key === "ArrowDown" ? 1 : -1));
    } else if (event.key === "Enter") {
      event.preventDefault();
      const chosen = expanded ? items.at(active) : undefined;
      if (chosen && active >= 0) pick(chosen);
      else {
        setOpen(false);
        onApply(text.trim());
      }
    } else if (event.key === "Escape" && expanded) {
      event.preventDefault();
      setOpen(false);
      setActive(-1);
    }
  }

  return (
    // 265 px: the width the browser gives the render's `<input type="search">`, which sets none; it still fits a phone.
    <div className="relative w-[265px] max-w-full">
      <Field label={t(locale, "admin", "users.search")} id={SEARCH_INPUT_ID}>
        <Input
          type="search"
          role="combobox"
          autoComplete="off"
          spellCheck={false}
          aria-autocomplete="list"
          aria-expanded={expanded}
          aria-controls={listboxId}
          {...(expanded && active >= 0 ? { "aria-activedescendant": optionId(active) } : {})}
          value={text}
          onChange={(event) => {
            setText(event.target.value);
            setOpen(true);
            setActive(-1);
            if (event.target.value.trim() === "") onApply("");
          }}
          onKeyDown={onKeyDown}
          onBlur={() => {
            setOpen(false);
          }}
        />
      </Field>
      <SuggestionList
        locale={locale}
        id={listboxId}
        items={expanded ? items : []}
        active={active}
        optionId={optionId}
        onPick={pick}
      />
    </div>
  );
}
