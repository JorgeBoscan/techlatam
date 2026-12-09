import type { ReactElement } from "react";

import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import { type AddJobErrors, type AddJobField, type AddJobValues, LIMITS } from "./validate";

/** Two fields side by side while 200 px each fit, one under the other when they don't (`auto-fit, minmax(200px, 1fr)`). */
const PAIR = "grid grid-cols-[repeat(auto-fit,minmax(200px,1fr))] gap-3";

export interface FieldsProps {
  readonly locale: Locale;
  readonly values: AddJobValues;
  readonly errors: AddJobErrors;
  readonly onChange: (field: AddJobField, value: string) => void;
  readonly onBlur: (field: AddJobField) => void;
}

/** The message under a failing field, from the code the check (or the server) gave it. */
function messageFor(locale: Locale, field: AddJobField, errors: AddJobErrors): string | undefined {
  // eslint-disable-next-line security/detect-object-injection -- `field` is the closed AddJobField union.
  const code = errors[field];
  if (code === "required") return t(locale, "add-job", "errors.required");
  if (code === "invalid_url") return t(locale, "add-job", "errors.invalidUrl");
  // eslint-disable-next-line security/detect-object-injection -- same closed union.
  if (code === "too_long") return t(locale, "add-job", "errors.tooLong", { max: LIMITS[field].max });
  return undefined;
}

/** One text input of the dialog: label, control and its error, tied together by `Field`. */
function TextField({
  field,
  type = "text",
  ...p
}: FieldsProps & { readonly field: AddJobField; readonly type?: "text" | "url" }): ReactElement {
  return (
    <Field
      id={`aj-${field}`}
      label={t(p.locale, "add-job", `fields.${field}`)}
      error={messageFor(p.locale, field, p.errors)}
    >
      <Input
        type={type}
        name={field}
        // eslint-disable-next-line security/detect-object-injection -- `field` is the closed AddJobField union.
        value={p.values[field]}
        autoComplete="off"
        onChange={(event) => {
          p.onChange(field, event.target.value);
        }}
        onBlur={() => {
          p.onBlur(field);
        }}
      />
    </Field>
  );
}

/**
 * The six fields of AddJob.dc.html and no others: the link, Company + Job title, Location + Salary and Notes
 * (3 rows). The link is a plain text value: nothing here, or anywhere in the page, requests or previews it. The
 * Notes box keeps the render's own look (radius 8, padding 10, 14 px), which differs from the single-line controls.
 */
export function AddJobFields(props: FieldsProps): ReactElement {
  const { locale, values, errors, onChange, onBlur } = props;
  return (
    <>
      <TextField {...props} field="url" type="url" />
      <div className={PAIR}>
        <TextField {...props} field="company" />
        <TextField {...props} field="title" />
      </div>
      <div className={PAIR}>
        <TextField {...props} field="location" />
        <TextField {...props} field="salary" />
      </div>
      <Field id="aj-notes" label={t(locale, "add-job", "fields.notes")} error={messageFor(locale, "notes", errors)}>
        <Textarea
          name="notes"
          rows={3}
          value={values.notes}
          className="min-h-0! rounded-lg! p-2.5! text-[14px]! leading-[normal]!"
          onChange={(event) => {
            onChange("notes", event.target.value);
          }}
          onBlur={() => {
            onBlur("notes");
          }}
        />
      </Field>
    </>
  );
}
