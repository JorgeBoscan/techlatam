"use client";

import { type ReactElement, useId, useState } from "react";

import { DIALOG_PRIMARY_BUTTON, DIALOG_SECONDARY_BUTTON, PAGE_PRIMARY_BUTTON } from "@/components/ui/button-classes";
import {
  DialogClose,
  DialogCloseButton,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogRoot,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { useCreateToken } from "@/lib/queries/me";

import { TokenShown } from "./token-shown";

/**
 * The contract (`createMyToken`) puts no `maxLength` on the name, so this
 * cap is the website's own: long enough for F1's example ("Claude Desktop
 * on my laptop") and short enough that the list stays readable. If the API
 * ever adds a bound, this must follow it rather than guess.
 */
const MAX_NAME_LENGTH = 80;

/**
 * Naming -> Created (data-model.md, "Token creation"). Confirming is not a
 * state this holds: confirming *is* dropping the value, which returns to
 * `naming` with the dialog closed.
 */
type Phase = { readonly step: "naming" } | { readonly step: "created"; readonly token: string; readonly name: string };

/** TokenCreate.dc.html: title and close, intro, the name field, its help text at the dialog's 18 px gap, the buttons. */
function NamingStep({
  locale,
  name,
  error,
  pending,
  onNameChange,
  onSubmit,
}: {
  readonly locale: Locale;
  readonly name: string;
  readonly error: string | undefined;
  readonly pending: boolean;
  readonly onNameChange: (next: string) => void;
  readonly onSubmit: () => void;
}): ReactElement {
  // Not a fixed id: two token forms on one page (the dialog and onboarding's panel) must not share one.
  const fieldId = useId();
  return (
    <DialogContent
      maxWidth={520}
      onOpenAutoFocus={(event) => {
        // The name is the one thing to do here: start typing straight away (Radix would focus the close button).
        event.preventDefault();
        document.getElementById(fieldId)?.focus();
      }}
    >
      <DialogHeader>
        <DialogTitle>{t(locale, "connect", "create.heading")}</DialogTitle>
        <DialogCloseButton label={t(locale, "connect", "create.close")} />
      </DialogHeader>
      <DialogDescription>{t(locale, "connect", "create.intro")}</DialogDescription>
      {/* `contents`: the form adds no box, so its children sit in the dialog's own 18 px column. */}
      <form
        noValidate
        className="contents"
        onSubmit={(event) => {
          event.preventDefault();
          onSubmit();
        }}
      >
        <Field id={fieldId} label={t(locale, "connect", "create.nameLabel")} error={error} required requiredMarker="">
          <Input
            data-testid="token-name"
            value={name}
            maxLength={MAX_NAME_LENGTH}
            placeholder={t(locale, "connect", "create.namePlaceholder")}
            aria-describedby={error ? `${fieldId}-help ${fieldId}-error` : `${fieldId}-help`}
            onChange={(event) => {
              onNameChange(event.target.value);
            }}
          />
        </Field>
        <p id={`${fieldId}-help`} className="m-0 text-[13px] leading-[1.6] text-muted">
          {t(locale, "connect", "create.nameDescription")}
        </p>
        <DialogFooter>
          <DialogClose className={DIALOG_SECONDARY_BUTTON}>{t(locale, "connect", "create.cancel")}</DialogClose>
          {/* aria-disabled, not disabled, while the request is in flight: double submission would create two tokens
              and show the user one (T089), and a disabled button cannot keep the keyboard focus. */}
          <button
            type="submit"
            data-testid="token-submit"
            aria-disabled={pending}
            className={DIALOG_PRIMARY_BUTTON}
            onClick={(event) => {
              if (pending) event.preventDefault();
            }}
          >
            {pending ? t(locale, "connect", "create.submitting") : t(locale, "connect", "create.submit")}
          </button>
        </DialogFooter>
      </form>
    </DialogContent>
  );
}

/**
 * Token creation (T089): the naming dialog, then `TokenShown`.
 *
 * **The value lives in this component's local `phase` state and nowhere
 * else.** Not in the query cache (`useCreateToken` keeps it out and
 * removes its own mutation entry; see `queries/me.ts`), not in
 * `localStorage` or `sessionStorage`, not in the URL, not in an error
 * message, and **never in a log or an error report**. If you are here to
 * add telemetry, a breadcrumb or a debug line: `phase.token` must not
 * appear in it, and `create-dialog.test.tsx` asserts that by capturing
 * console output across the whole flow.
 *
 * Closing (Cancel, the close button, Escape or "Done, I copied it") discards the value. While the token is shown only
 * "Done" closes it (see `token-shown.tsx`). The open state is the caller's, so the Setup steps dialog can hand over
 * to this one.
 */
export function CreateTokenDialog({
  locale,
  open,
  onOpenChange,
}: {
  readonly locale: Locale;
  readonly open: boolean;
  readonly onOpenChange: (open: boolean) => void;
}): ReactElement {
  const [phase, setPhase] = useState<Phase>({ step: "naming" });
  const [name, setName] = useState("");
  const [error, setError] = useState<string | undefined>(undefined);
  const create = useCreateToken();

  function handleOpenChange(next: boolean): void {
    onOpenChange(next);
    if (!next) {
      // The value is dropped here, in every closing path. `create.reset()`
      // clears the mutation observer's own `data` as well, so no copy of
      // it outlives the dialog anywhere in this component tree.
      setPhase({ step: "naming" });
      setName("");
      setError(undefined);
      create.reset();
    }
  }

  function submit(): void {
    if (create.isPending) return;
    const trimmed = name.trim();
    if (trimmed === "") {
      setError(t(locale, "connect", "create.nameRequired"));
      return;
    }
    // `maxLength` on the input is the native guard; this is the one that
    // holds if the value ever arrives another way.
    if (trimmed.length > MAX_NAME_LENGTH) {
      setError(t(locale, "connect", "create.nameTooLong", { max: MAX_NAME_LENGTH }));
      return;
    }
    setError(undefined);
    create.mutate(
      { name: trimmed },
      {
        onSuccess: (created) => {
          setPhase({ step: "created", token: created.token, name: created.name });
        },
        // The error message never carries the response, only a fixed
        // string: a failed creation must not imply a token exists.
        onError: () => {
          setError(t(locale, "connect", "create.failed"));
        },
      },
    );
  }

  return (
    <DialogRoot open={open} onOpenChange={handleOpenChange}>
      <DialogTrigger data-testid="token-create-trigger" className={PAGE_PRIMARY_BUTTON}>
        {t(locale, "connect", "create.trigger")}
      </DialogTrigger>
      {phase.step === "naming" ? (
        <NamingStep
          key="naming"
          locale={locale}
          name={name}
          error={error}
          pending={create.isPending}
          onNameChange={setName}
          onSubmit={submit}
        />
      ) : (
        <TokenShown
          key="created"
          locale={locale}
          token={phase.token}
          name={phase.name}
          onDone={() => {
            handleOpenChange(false);
          }}
        />
      )}
    </DialogRoot>
  );
}
