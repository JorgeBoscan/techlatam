import type { ReactElement } from "react";
import { useId } from "react";

import type { FilterOption } from "./filter-options";

/**
 * One F9 filter fieldset (work mode, role family, seniority, employment
 * type or languages): a `<fieldset>`/`<legend>` of plain checkboxes, the
 * same pattern `Today.dc.html` draws, each a real ≥44 px target. Shared
 * by every facet so there is exactly one place that wires a checkbox's
 * checked/toggle behaviour (T072: "one state object drives both
 * layouts" — this is also "one component drives every facet").
 */
export function CheckboxGroup<T extends string>({
  legend,
  options,
  selected,
  onChange,
}: {
  readonly legend: string;
  readonly options: readonly FilterOption<T>[];
  readonly selected: readonly T[];
  readonly onChange: (next: readonly T[]) => void;
}): ReactElement {
  const groupId = useId();

  function toggle(value: T): void {
    const next = selected.includes(value) ? selected.filter((item) => item !== value) : [...selected, value];
    onChange(next);
  }

  return (
    <fieldset className="flex flex-col gap-1">
      <legend className="pb-1 text-sm font-semibold text-text">{legend}</legend>
      {options.map((option) => {
        const inputId = `${groupId}-${option.value}`;
        return (
          <div key={option.value} className="flex min-h-11 items-center gap-2">
            <input
              id={inputId}
              type="checkbox"
              checked={selected.includes(option.value)}
              onChange={() => {
                toggle(option.value);
              }}
              className="size-5"
            />
            <label htmlFor={inputId} className="text-sm text-text">
              {option.label}
            </label>
          </div>
        );
      })}
    </fieldset>
  );
}
