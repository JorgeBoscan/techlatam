import type { ReactElement, ReactNode } from "react";
import { useId } from "react";

import { cn } from "@/components/ui/cn";

import type { FilterOption } from "./filter-options";

/**
 * One filter fieldset as Today.dc.html draws it: no border, 2 px between rows, a 14 / 600 legend, a `line` divider
 * under it (`padding: 0 0 16px; border-bottom: 1px solid line`).
 */
export function FilterFieldset({
  legend,
  children,
}: {
  readonly legend: string;
  readonly children: ReactNode;
}): ReactElement {
  return (
    <fieldset className="m-0 flex min-w-0 flex-col gap-0.5 border-b border-border p-0 pb-4">
      <legend className="p-0 pb-2 text-sm font-semibold text-text">{legend}</legend>
      {children}
    </fieldset>
  );
}

/**
 * An 18 px checkbox and its 14 px label in one `<label>`, 36 px high as drawn (`min-height: 36px`). The invisible
 * `span` grows the tap area to 38 px, the most that fits between rows 2 px apart (standing rule: the design's
 * spacing wins, the tap area is as large as fits). `compact={false}` is the full 44 px row the phone dialog uses,
 * which no render draws.
 */
export function CheckboxRow({
  label,
  checked,
  onChange,
  compact = true,
  disabled = false,
}: {
  readonly label: string;
  readonly checked: boolean;
  readonly onChange: (checked: boolean) => void;
  readonly compact?: boolean;
  readonly disabled?: boolean;
}): ReactElement {
  return (
    <label
      className={cn(
        "relative flex items-center gap-2.5 text-sm text-text",
        disabled ? "cursor-not-allowed opacity-60" : "cursor-pointer",
        compact ? "min-h-9" : "min-h-11",
      )}
    >
      <input
        type="checkbox"
        checked={checked}
        disabled={disabled}
        onChange={(event) => {
          onChange(event.target.checked);
        }}
        className="relative z-10 m-0 size-[18px] flex-none cursor-[inherit] accent-accent"
      />
      {label}
      {compact && <span aria-hidden="true" className="absolute inset-x-0 -inset-y-px" />}
    </label>
  );
}

/** One F9 facet: a fieldset of checkboxes, all through the same `CheckboxRow`. */
export function CheckboxGroup<T extends string>({
  legend,
  options,
  selected,
  onChange,
  compact,
}: {
  readonly legend: string;
  readonly options: readonly FilterOption<T>[];
  readonly selected: readonly T[];
  readonly onChange: (next: readonly T[]) => void;
  readonly compact?: boolean;
}): ReactElement {
  const groupId = useId();

  return (
    <FilterFieldset legend={legend}>
      {options.map((option) => (
        <CheckboxRow
          key={`${groupId}-${option.value}`}
          label={option.label}
          checked={selected.includes(option.value)}
          compact={compact ?? true}
          onChange={(checked) => {
            onChange(checked ? [...selected, option.value] : selected.filter((item) => item !== option.value));
          }}
        />
      ))}
    </FilterFieldset>
  );
}
