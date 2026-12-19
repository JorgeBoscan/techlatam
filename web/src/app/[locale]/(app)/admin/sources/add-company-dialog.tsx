"use client";

import { type ReactElement, type RefObject, type SyntheticEvent, useRef, useState } from "react";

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
import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Select } from "@/components/ui/select";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { failureCodeOf, fieldErrorsOf, type NewCompany, useAddCompany } from "@/lib/queries/admin-companies";

import { ADD_SOURCES, boardPattern, MAX_NAME_CHARS } from "./companies-model";

type FieldName = "name" | "source" | "board";
type Errors = Partial<Record<FieldName, string>>;

/** The client's checks mirror the API's (the server decides): a name of 1 to 200 characters, a board id of the ATS's pattern. */
function validate(locale: Locale, form: NewCompany): Errors {
  const name = form.name.trim();
  return {
    ...(name === "" ? { name: t(locale, "admin", "companies.dialog.error.nameRequired") } : {}),
    ...(name.length > MAX_NAME_CHARS ? { name: t(locale, "admin", "companies.dialog.error.nameTooLong") } : {}),
    ...(boardPattern(form.source).test(form.board.trim())
      ? {}
      : { board: t(locale, "admin", "companies.dialog.error.boardInvalid") }),
  };
}

/** What a refusal puts where: 400 `invalid` under its fields, 409 `exists` under Board id; the rest is a line of the dialog. */
function refusal(locale: Locale, error: unknown, form: NewCompany): { fields: Errors; line: string | undefined } {
  const pointers = fieldErrorsOf(error);
  if (pointers.length > 0) return { fields: serverFields(locale, pointers, form), line: undefined };
  const code = failureCodeOf(error);
  if (code === "exists")
    return { fields: { board: t(locale, "admin", "companies.dialog.error.exists") }, line: undefined };
  const key = code === "host_site" ? "companies.dialog.error.hostSite" : "companies.dialog.error.unavailable";
  return { fields: {}, line: t(locale, "admin", key) };
}

function serverFields(locale: Locale, pointers: readonly string[], form: NewCompany): Errors {
  const nameKey = form.name.trim() === "" ? "nameRequired" : "nameTooLong";
  return {
    ...(pointers.includes("/name") ? { name: t(locale, "admin", `companies.dialog.error.${nameKey}`) } : {}),
    ...(pointers.includes("/source") ? { source: t(locale, "admin", "companies.dialog.error.hostSite") } : {}),
    ...(pointers.includes("/board") ? { board: t(locale, "admin", "companies.dialog.error.boardInvalid") } : {}),
  };
}

type Setter = (field: FieldName) => (event: { target: { value: string } }) => void;

/** The three fields: name, ATS (the four whose ids are path segments) and board id, each with its own message. */
function Fields({
  locale,
  form,
  errors,
  set,
}: {
  readonly locale: Locale;
  readonly form: NewCompany;
  readonly errors: Errors;
  readonly set: Setter;
}): ReactElement {
  return (
    <>
      <Field label={t(locale, "admin", "companies.dialog.name")} error={errors.name} id="add-name" required>
        <Input value={form.name} onChange={set("name")} autoComplete="off" />
      </Field>
      <Field
        label={t(locale, "admin", "companies.dialog.ats")}
        description={t(locale, "admin", "companies.dialog.atsHint")}
        error={errors.source}
        id="add-source"
      >
        <Select value={form.source} onChange={set("source")}>
          {ADD_SOURCES.map((s) => (
            <option key={s.key} value={s.key}>
              {s.name}
            </option>
          ))}
        </Select>
      </Field>
      <Field
        label={t(locale, "admin", "companies.dialog.board")}
        description={t(locale, "admin", "companies.dialog.boardHint")}
        error={errors.board}
        id="add-board"
        required
      >
        <Input
          value={form.board}
          onChange={set("board")}
          autoComplete="off"
          autoCapitalize="none"
          spellCheck={false}
          inputMode="text"
          pattern={boardPattern(form.source).source}
        />
      </Field>
    </>
  );
}

function AddForm({ locale, onDone }: { readonly locale: Locale; readonly onDone: () => void }): ReactElement {
  const [form, setForm] = useState<NewCompany>({ name: "", source: ADD_SOURCES[0]?.key ?? "", board: "" });
  const [errors, setErrors] = useState<Errors>({});
  const [line, setLine] = useState<string | undefined>(undefined);
  const root = useRef<HTMLFormElement>(null);
  const add = useAddCompany();
  const set = (field: FieldName) => (event: { target: { value: string } }) => {
    setForm((prev) => ({ ...prev, [field]: event.target.value }));
  };

  function submit(event: SyntheticEvent<HTMLFormElement>): void {
    event.preventDefault();
    if (add.isPending) return;
    const found = validate(locale, form);
    setErrors(found);
    setLine(undefined);
    if (Object.keys(found).length > 0) {
      const first = root.current?.elements.namedItem(found.name ? "add-name" : "add-board");
      if (first instanceof HTMLElement) first.focus();
      return;
    }
    add.mutate(
      { name: form.name.trim(), source: form.source, board: form.board.trim() },
      {
        onSuccess: onDone,
        onError: (error) => {
          const next = refusal(locale, error, form);
          setErrors(next.fields);
          setLine(next.line);
        },
      },
    );
  }

  return (
    <form ref={root} onSubmit={submit} noValidate className="flex flex-col gap-[18px]">
      <Fields locale={locale} form={form} errors={errors} set={set} />
      {line && (
        <p role="alert" className="m-0 text-[14px] leading-[1.6] text-danger">
          {line}
        </p>
      )}
      <DialogFooter>
        <DialogClose type="button" className={DIALOG_SECONDARY_BUTTON}>
          {t(locale, "admin", "companies.dialog.cancel")}
        </DialogClose>
        <button type="submit" aria-disabled={add.isPending} className={DIALOG_PRIMARY_BUTTON}>
          {t(locale, "admin", "companies.dialog.submit")}
        </button>
      </DialogFooter>
    </form>
  );
}

/**
 * The Add dialog. No render shows it: it is the grant dialog's frame (480 px card, full screen at 640 px and below, title
 * with the 44 px close button, a sentence, Cancel then the accent action) with the text controls of Onboarding. The ATS
 * offers the four whose company ids are path segments (never a host). Focus opens in Company name and returns to
 * "+ Add company"; the form resets each time it opens, because it unmounts with the dialog.
 */
export function AddCompanyDialog({
  locale,
  open,
  onOpenChange,
  returnTo,
}: {
  readonly locale: Locale;
  readonly open: boolean;
  readonly onOpenChange: (open: boolean) => void;
  readonly returnTo: RefObject<HTMLElement | null>;
}): ReactElement {
  return (
    <DialogRoot open={open} onOpenChange={onOpenChange}>
      <DialogContent
        maxWidth={480}
        onOpenAutoFocus={(event) => {
          event.preventDefault();
          if (event.target instanceof HTMLElement) event.target.querySelector("input")?.focus();
        }}
        onCloseAutoFocus={(event) => {
          event.preventDefault();
          returnTo.current?.focus();
        }}
      >
        <DialogHeader>
          <DialogTitle className="min-w-0 [overflow-wrap:break-word]">
            {t(locale, "admin", "companies.dialog.title")}
          </DialogTitle>
          <DialogCloseButton label={t(locale, "admin", "companies.dialog.close")} />
        </DialogHeader>
        <DialogDescription className="text-[14px]!">{t(locale, "admin", "companies.dialog.body")}</DialogDescription>
        <AddForm
          locale={locale}
          onDone={() => {
            onOpenChange(false);
          }}
        />
      </DialogContent>
    </DialogRoot>
  );
}
