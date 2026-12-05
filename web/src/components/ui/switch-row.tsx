"use client";

import type { ComponentPropsWithoutRef, ReactElement } from "react";
import { useId } from "react";

import { Switch } from "./switch";

type SwitchRowProps = Omit<ComponentPropsWithoutRef<typeof Switch>, "id"> & {
  label: string;
  description?: string | undefined;
  id?: string | undefined;
};

/**
 * `Switch` (T022) composed with a label and description, for Settings.
 * Wrapping the whole row in a `<label>` makes the whole row a click
 * target, including the description — but the label's accessible-name
 * computation would otherwise fold the description's text into the
 * switch's name too, so `aria-label` is set explicitly to just the
 * label text (it outranks the implicit `<label>` association).
 */
export function SwitchRow({ label, description, id, ...switchProps }: Readonly<SwitchRowProps>): ReactElement {
  const autoId = useId();
  const switchId = id ?? autoId;
  const descriptionId = description ? `${switchId}-description` : undefined;

  return (
    <label htmlFor={switchId} className="flex min-h-11 cursor-pointer items-start justify-between gap-4 py-4">
      <span className="flex flex-col gap-1">
        <span className="text-[15px] font-semibold text-text">{label}</span>
        {description && (
          <span id={descriptionId} className="text-[13px] leading-[1.6] text-muted">
            {description}
          </span>
        )}
      </span>
      <Switch id={switchId} aria-label={label} aria-describedby={descriptionId} {...switchProps} />
    </label>
  );
}
