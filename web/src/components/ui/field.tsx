"use client";

import type { ReactElement, ReactNode } from "react";
import { createContext, useContext, useId } from "react";

import { cn } from "./cn";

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
        <p id={descriptionId} className="text-sm text-muted">
          {description}
        </p>
      )}
      {error && (
        <p id={errorId} role="alert" className="text-sm text-danger">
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
    <div className={cn("flex flex-col gap-1.5", className)}>
      <label htmlFor={controlId} className={cn("text-sm font-medium text-text", hideLabel && "sr-only")}>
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
