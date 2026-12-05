"use client";

import type { ReactElement, ReactNode } from "react";
import { createContext, useContext, useId } from "react";

import { cn } from "./cn";

/**
 * The shared look of a text control (Onboarding.dc.html `input#ob-city`): radius 10, `line` border, `surface`
 * fill, 12 px side padding, 15 px text, 46 px minimum height. The focus ring is `accent-text`, which keeps
 * 3:1 against `surface` and `bg` in both themes (contrast.test.ts); the design draws only the browser default.
 */
export const CONTROL_CLASSES = cn(
  "box-border min-h-[46px] w-full rounded-[10px] border border-border bg-surface px-3 py-[11px] text-[15px] text-text",
  "placeholder:text-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent-text",
  "aria-[invalid=true]:border-danger",
);

interface FieldContextValue {
  controlId: string;
  describedBy: string | undefined;
  invalid: boolean;
  required: boolean;
}

const FieldContext = createContext<FieldContextValue | null>(null);

/**
 * Reads the field a control is composed inside, if any. `Input`,
 * `Textarea` and `Select` call this so a control rendered inside a
 * `Field` automatically gets the right `id`, `aria-describedby`,
 * `aria-invalid` and `required`/`aria-required` without the caller wiring
 * them by hand.
 */
export function useFieldControlProps(explicitId?: string): {
  id: string | undefined;
  "aria-describedby": string | undefined;
  "aria-invalid": boolean | undefined;
  required: boolean | undefined;
  "aria-required": boolean | undefined;
} {
  const field = useContext(FieldContext);
  if (!field) {
    return {
      id: explicitId,
      "aria-describedby": undefined,
      "aria-invalid": undefined,
      required: undefined,
      "aria-required": undefined,
    };
  }
  return {
    id: explicitId ?? field.controlId,
    "aria-describedby": field.describedBy,
    "aria-invalid": field.invalid || undefined,
    required: field.required || undefined,
    "aria-required": field.required || undefined,
  };
}

interface FieldProps {
  /** The field's visible (or screen-reader-only, see `hideLabel`) label text. */
  label: string;
  /** Helper text shown under the control, referenced by `aria-describedby`. */
  description?: string | undefined;
  /** Validation error. Shown under the control and announced (`role="alert"`). */
  error?: string | undefined;
  /**
   * Marks the field required. The control inside gets `required`/`aria-required`
   * via `useFieldControlProps`; `requiredMarker` supplies only the visible text
   * next to the label (rendered `aria-hidden`, since the control's own `required`
   * attribute is what assistive technology actually announces).
   */
  required?: boolean;
  requiredMarker?: string | undefined;
  /** Prefixes the error text for assistive technology, e.g. "Error:". */
  errorPrefix?: string | undefined;
  /** Visually hides the label while keeping it as the control's accessible name. */
  hideLabel?: boolean;
  id?: string | undefined;
  className?: string | undefined;
  children: ReactNode;
}

interface FieldMessagesProps {
  description?: string | undefined;
  descriptionId: string | undefined;
  error?: string | undefined;
  errorId: string | undefined;
  errorPrefix?: string | undefined;
}

/** The description and error text, in that stable order. */
function FieldMessages({
  description,
  descriptionId,
  error,
  errorId,
  errorPrefix,
}: Readonly<FieldMessagesProps>): ReactElement {
  return (
    <>
      {description && (
        <p id={descriptionId} className="m-0 text-[13px] leading-[1.6] text-muted">
          {description}
        </p>
      )}
      {error && (
        <p id={errorId} role="alert" className="m-0 text-[13px] leading-[1.6] text-danger">
          {errorPrefix && <span>{errorPrefix} </span>}
          {error}
        </p>
      )}
    </>
  );
}

/**
 * One labelled, error-capable field pattern (T023): owns the label,
 * description and error relationship so no later form invents its own.
 * The control itself (`Input`, `Textarea`, `Select`, or anything calling
 * `useFieldControlProps`) is rendered as `children`.
 */
export function Field({
  label,
  description,
  error,
  required = false,
  requiredMarker,
  errorPrefix,
  hideLabel = false,
  id,
  className,
  children,
}: Readonly<FieldProps>): ReactElement {
  const autoId = useId();
  const controlId = id ?? autoId;
  const descriptionId = description ? `${controlId}-description` : undefined;
  const errorId = error ? `${controlId}-error` : undefined;
  // Stable order: description before error, whichever combination is present.
  const describedBy = [descriptionId, errorId].filter(Boolean).join(" ") || undefined;

  return (
    <div className={cn("flex min-w-0 flex-col gap-1.5", className)}>
      <label htmlFor={controlId} className={cn("text-[13px] font-semibold text-text", hideLabel && "sr-only")}>
        {label}
        {required && <span aria-hidden="true"> {requiredMarker ?? "*"}</span>}
      </label>
      <FieldContext.Provider value={{ controlId, describedBy, invalid: Boolean(error), required }}>
        {children}
      </FieldContext.Provider>
      <FieldMessages
        description={description}
        descriptionId={descriptionId}
        error={error}
        errorId={errorId}
        errorPrefix={errorPrefix}
      />
    </div>
  );
}
