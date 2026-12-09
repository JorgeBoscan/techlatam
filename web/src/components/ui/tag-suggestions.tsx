"use client";

import type { KeyboardEvent, ReactElement } from "react";
import { useId, useState } from "react";

/** A tag input that only takes values from a list: what is typed filters it, and only a picked option is added. */
export interface TagSuggest {
  /** The options for what has been typed, as the labels the tags show. */
  options: (draft: string) => string[];
  /** Said under the field when Enter is pressed on text no option matches. */
  noMatchMessage: string;
  /** The list's accessible name. */
  listLabel: string;
}

interface Suggestions {
  options: string[];
  active: number;
  inputProps: {
    role: "combobox";
    "aria-expanded": boolean;
    "aria-controls": string;
    "aria-autocomplete": "list";
    "aria-activedescendant"?: string;
  };
  listId: string;
  optionId: (index: number) => string;
  /** Re-opens the list for new text, highlighting the first option. */
  reset: () => void;
  /** Arrow keys, Enter and Escape; `true` when the key was handled here. */
  handleKey: (event: KeyboardEvent<HTMLInputElement>, pick: (label: string) => void, noMatch: () => void) => boolean;
}

/** Down past the last wraps to the first; Up from the first to the last. */
function nextActive(current: number, count: number, step: 1 | -1): number {
  if (count === 0) return -1;
  return (current + step + count) % count;
}

/**
 * The combobox state of a suggesting tag input: the options for the draft, the highlighted one, and the ARIA wiring
 * (`aria-activedescendant`, so focus stays in the field), as in the admin user search.
 */
export function useTagSuggestions(suggest: TagSuggest | undefined, draft: string): Suggestions {
  const listId = useId();
  const [open, setOpen] = useState(true);
  const [active, setActive] = useState(0);
  const options = suggest !== undefined && open && draft.trim() !== "" ? suggest.options(draft) : [];
  const optionId = (index: number): string => `${listId}-option-${String(index)}`;
  const expanded = options.length > 0;

  function handleKey(
    event: KeyboardEvent<HTMLInputElement>,
    pick: (label: string) => void,
    noMatch: () => void,
  ): boolean {
    const chosen = options.at(active);
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      setOpen(true);
      setActive(nextActive(active, options.length, event.key === "ArrowDown" ? 1 : -1));
    } else if (event.key === "Escape" && expanded) {
      event.preventDefault();
      setOpen(false);
    } else if (event.key === "Enter") {
      event.preventDefault();
      if (chosen !== undefined) pick(chosen);
      else if (draft.trim() !== "") noMatch();
    } else {
      return false;
    }
    return true;
  }

  return {
    options,
    active,
    listId,
    optionId,
    inputProps: {
      role: "combobox",
      "aria-expanded": expanded,
      "aria-controls": listId,
      "aria-autocomplete": "list",
      ...(expanded && active >= 0 && { "aria-activedescendant": optionId(active) }),
    },
    reset: () => {
      setOpen(true);
      setActive(0);
    },
    handleKey,
  };
}

/** The option list: the menus' own look (`surface`, `border`, radius 14, menu shadow), 44 px options. */
export function TagSuggestionList({
  suggestions,
  label,
  onPick,
}: Readonly<{ suggestions: Suggestions; label: string; onPick: (label: string) => void }>): ReactElement {
  const { options, active, listId, optionId } = suggestions;
  return (
    <ul
      id={listId}
      role="listbox"
      aria-label={label}
      hidden={options.length === 0}
      className="absolute top-full left-0 z-30 m-0 mt-1.5 box-border w-full list-none rounded-[14px] border border-border bg-surface p-1.5 shadow-menu"
    >
      {options.map((option, index) => (
        <li
          key={option}
          id={optionId(index)}
          role="option"
          aria-selected={index === active}
          onMouseDown={(event) => {
            event.preventDefault(); // keep focus in the field while the option is clicked
          }}
          onClick={() => {
            onPick(option);
          }}
          className={`flex min-h-11 cursor-pointer items-center rounded-[10px] px-3 text-[15px] font-medium text-text ${
            index === active ? "bg-chip" : ""
          }`}
        >
          {option}
        </li>
      ))}
    </ul>
  );
}
