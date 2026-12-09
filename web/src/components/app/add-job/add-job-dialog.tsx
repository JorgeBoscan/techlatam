"use client";

import { useRouter } from "next/navigation";
import { type ReactElement, useRef, useState } from "react";

import { DIALOG_PRIMARY_BUTTON, DIALOG_SECONDARY_BUTTON } from "@/components/ui/button-classes";
import {
  DialogClose,
  DialogCloseButton,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogRoot,
  DialogTitle,
} from "@/components/ui/dialog";
import { t } from "@/i18n/dictionaries";
import { type Locale, localePath } from "@/i18n/locales";

import { AddJobCounter, type ReachedLimit, reachedLimit } from "./add-job-counter";
import { AddJobFields } from "./add-job-fields";
import { classifyFailure, useAddedJobsUsage, useAddJob } from "./use-add-job";
import {
  type AddJobErrors,
  type AddJobField,
  type AddJobValues,
  checkField,
  EMPTY_VALUES,
  firstInvalid,
  validateAddJob,
} from "./validate";

/** Where Close, Cancel and a successful add return to: the page the user came from. */
export type AddJobFrom = "today" | "applications";

export function parseFrom(raw: string | null): AddJobFrom {
  return raw === "applications" ? "applications" : "today";
}

const COUNTER_ID = "aj-counter";

/** The request body: the six fields, trimmed, with an empty optional one left out. */
function toBody(values: AddJobValues): { url: string; company: string; title: string } & Partial<AddJobValues> {
  const trimmed = (field: AddJobField): string => values[field].trim(); // eslint-disable-line security/detect-object-injection -- closed union
  return {
    url: trimmed("url"),
    company: trimmed("company"),
    title: trimmed("title"),
    ...(trimmed("location") ? { location: trimmed("location") } : {}),
    ...(trimmed("salary") ? { salary: trimmed("salary") } : {}),
    ...(trimmed("notes") ? { notes: trimmed("notes") } : {}),
  };
}

function focusFirstInvalid(errors: AddJobErrors): void {
  const first = firstInvalid(errors);
  if (first) document.getElementById(`aj-${first.field}`)?.focus();
}

/** The form's state and its four outcomes: field errors, the limit, a server error, and success (back to `from`). */
function useAddJobForm(
  locale: Locale,
  from: AddJobFrom,
): {
  values: AddJobValues;
  errors: AddJobErrors;
  serverError: boolean;
  limit: ReachedLimit | undefined;
  pending: boolean;
  change: (field: AddJobField, value: string) => void;
  blur: (field: AddJobField) => void;
  submit: () => void;
  close: () => void;
} {
  const router = useRouter();
  const usage = useAddedJobsUsage();
  const add = useAddJob();
  const [values, setValues] = useState<AddJobValues>(EMPTY_VALUES);
  const [errors, setErrors] = useState<AddJobErrors>({});
  const [serverError, setServerError] = useState(false);
  // A field counts as touched once the user has typed in it: tabbing or clicking through an empty one is not an error
  // yet, and an error that appears on blur would shift the buttons away from the click that caused it.
  const touched = useRef(new Set<AddJobField>());
  const [limitFrom429, setLimitFrom429] = useState<ReachedLimit | undefined>(undefined);
  const close = (): void => {
    router.push(`${localePath(locale)}/${from}`);
  };
  const setFieldError = (field: AddJobField, value: string): void => {
    setErrors((previous) => ({ ...previous, [field]: checkField(field, value) }));
  };

  const submit = (): void => {
    if (add.isPending) return;
    const found = validateAddJob(values);
    setErrors(found);
    setServerError(false);
    if (firstInvalid(found)) {
      focusFirstInvalid(found);
      return;
    }
    add.mutate(toBody(values), {
      onSuccess: close,
      onError: (error) => {
        const failure = classifyFailure(error);
        if (failure.kind === "field") {
          setErrors(failure.errors);
          focusFirstInvalid(failure.errors);
        } else if (failure.kind === "limit") {
          setLimitFrom429({ limit: failure.limit, resetsAt: failure.resetsAt });
          void usage.refetch();
        } else setServerError(true);
      },
    });
  };

  return {
    values,
    errors,
    serverError,
    limit: limitFrom429 ?? reachedLimit(usage.data),
    pending: add.isPending,
    change: (field, value) => {
      touched.current.add(field);
      setValues((previous) => ({ ...previous, [field]: value }));
      // Once a field shows an error, it re-checks as the user types, so the message goes as soon as it is fixed.
      if (errors[field]) setFieldError(field, value); // eslint-disable-line security/detect-object-injection -- closed union
    },
    blur: (field) => {
      // eslint-disable-next-line security/detect-object-injection -- closed union
      if (touched.current.has(field)) setFieldError(field, values[field]);
    },
    submit,
    close,
  };
}

/**
 * The add-a-job dialog (AddJob.dc.html, F18): a route, `/[locale]/add-job?from=today|applications`, that draws the
 * design's dialog over the signed-in shell. Radix gives `role="dialog"`, `aria-modal`, the focus trap, Escape and
 * focus return; the panel (520 px, radius 18, padding 28, full screen on a phone) is the shared `DialogContent`.
 * The four states the render doesn't draw (maintainer-approved 2026-12-05): field errors, the limit reached, a server
 * error with the input kept, and success, which returns to `from` where the lists refetch.
 */
export function AddJobDialog({ locale, from }: { readonly locale: Locale; readonly from: AddJobFrom }): ReactElement {
  const usage = useAddedJobsUsage();
  const form = useAddJobForm(locale, from);
  const disabled = form.limit !== undefined;
  return (
    <DialogRoot
      open
      onOpenChange={(open) => {
        if (!open) form.close();
      }}
    >
      <DialogContent
        maxWidth={520}
        onOpenAutoFocus={(event) => {
          // Start typing straight away: the link is the first thing to enter (Radix would focus the close button).
          event.preventDefault();
          document.getElementById("aj-url")?.focus();
        }}
      >
        <DialogHeader>
          <DialogTitle>{t(locale, "add-job", "heading")}</DialogTitle>
          <DialogCloseButton label={t(locale, "add-job", "close")} />
        </DialogHeader>
        <DialogDescription className="text-[14px]!">{t(locale, "add-job", "intro")}</DialogDescription>
        {/* `contents`: the form adds no box, so its children sit in the dialog's own 18 px column. */}
        <form
          noValidate
          className="contents"
          onSubmit={(event) => {
            event.preventDefault();
            form.submit();
          }}
        >
          <AddJobFields
            locale={locale}
            values={form.values}
            errors={form.errors}
            onChange={form.change}
            onBlur={form.blur}
          />
          <AddJobCounter locale={locale} usage={usage.data} reached={form.limit} id={COUNTER_ID} />
          {form.serverError && (
            <p role="alert" className="m-0 text-[13px] leading-[1.6] text-danger">
              {t(locale, "add-job", "errors.server")}
            </p>
          )}
          <DialogFooter>
            <DialogClose className={DIALOG_SECONDARY_BUTTON}>{t(locale, "add-job", "cancel")}</DialogClose>
            <button
              type="submit"
              data-testid="add-job-submit"
              // Keeps the focus where it is, so a field's blur check cannot move this button before the click lands.
              onMouseDown={(event) => {
                event.preventDefault();
              }}
              disabled={disabled}
              aria-disabled={form.pending || undefined}
              aria-describedby={disabled ? COUNTER_ID : undefined}
              className={`${DIALOG_PRIMARY_BUTTON} disabled:cursor-not-allowed disabled:opacity-60`}
            >
              {form.pending ? t(locale, "add-job", "submitting") : t(locale, "add-job", "submit")}
            </button>
          </DialogFooter>
        </form>
      </DialogContent>
    </DialogRoot>
  );
}
