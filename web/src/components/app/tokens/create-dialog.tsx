"use client";

import { type ReactElement, useState } from "react";

import {
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogRoot,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { useCreateToken } from "@/lib/queries/me";

import { PRIMARY_BUTTON, SECONDARY_BUTTON } from "./button-classes";
import { CopyBlock } from "./copy-block";
import { SetupSteps } from "./setup-steps";

/**
 * The contract (`createMyToken`) puts no `maxLength` on the name, so this
 * cap is the website's own: long enough for F1's example ("Claude Desktop
 * on my laptop") and short enough that the list stays readable. Flagged
 * in this WP's handover note — if the API ever adds a bound, this must
 * follow it rather than guess.
 */
const MAX_NAME_LENGTH = 80;

/**
 * Naming -> Created -> Confirmed (data-model.md, "Token creation").
 * `Confirmed` is not a state this holds: confirming *is* dropping the
 * value, which returns to `naming` with the dialog closed.
 */
type Phase = { readonly step: "naming" } | { readonly step: "created"; readonly token: string; readonly name: string };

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
  return (
    <form
      className="flex flex-col gap-4"
      onSubmit={(event) => {
        event.preventDefault();
        onSubmit();
      }}
    >
      <Field
        label={t(locale, "connect", "create.nameLabel")}
        description={t(locale, "connect", "create.nameDescription")}
        error={error}
        required
      >
        <Input
          data-testid="token-name"
          value={name}
          maxLength={MAX_NAME_LENGTH}
          placeholder={t(locale, "connect", "create.namePlaceholder")}
          onChange={(event) => {
            onNameChange(event.target.value);
          }}
        />
      </Field>
      <div className="flex flex-wrap justify-end gap-2">
        <DialogClose className={SECONDARY_BUTTON}>{t(locale, "connect", "create.cancel")}</DialogClose>
        {/* Disabled while the request is in flight: double submission
            would create two tokens and show the user one (T089 edge case). */}
        <button type="submit" data-testid="token-submit" disabled={pending} className={PRIMARY_BUTTON}>
          {pending ? t(locale, "connect", "create.submitting") : t(locale, "connect", "create.submit")}
        </button>
      </div>
    </form>
  );
}

function CreatedStep({
  locale,
  phase,
  onConfirm,
}: {
  readonly locale: Locale;
  readonly phase: { readonly token: string; readonly name: string };
  readonly onConfirm: () => void;
}): ReactElement {
  return (
    <div className="flex flex-col gap-4">
      <p className="rounded-[10px] bg-warning-soft p-3 text-sm text-text" data-testid="token-once-warning">
        {t(locale, "connect", "create.onceWarning")}
      </p>
      <p className="text-sm text-muted">{t(locale, "connect", "create.shownIntro", { name: phase.name })}</p>
      <CopyBlock locale={locale} code={phase.token} testId="token-value" />
      <p className="text-sm text-text">{t(locale, "connect", "setup.filledIntro")}</p>
      <SetupSteps locale={locale} token={phase.token} />
      <div className="flex justify-end">
        <button type="button" data-testid="token-confirm" onClick={onConfirm} className={PRIMARY_BUTTON}>
          {t(locale, "connect", "create.confirm")}
        </button>
      </div>
    </div>
  );
}

/**
 * Token creation (T089) — the only place in the product that displays a
 * secret.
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
 * Closing — by the confirm button, by Cancel, or by Escape — discards the
 * value. An outside click does not close it (`dismissible={false}` in the
 * created state), because losing a secret to a stray click is not
 * recoverable; Escape still works, so the dialog stays keyboard-
 * escapable, and the warning above the value says what escaping costs
 * (data-model.md invariant 2).
 */
export function CreateTokenDialog({ locale }: { readonly locale: Locale }): ReactElement {
  const [open, setOpen] = useState(false);
  const [phase, setPhase] = useState<Phase>({ step: "naming" });
  const [name, setName] = useState("");
  const [error, setError] = useState<string | undefined>(undefined);
  const create = useCreateToken();

  function handleOpenChange(next: boolean): void {
    setOpen(next);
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
      <DialogTrigger data-testid="token-create-trigger" className={PRIMARY_BUTTON}>
        {t(locale, "connect", "create.trigger")}
      </DialogTrigger>
      <DialogContent dismissible={phase.step === "naming"} className="sm:max-w-2xl">
        <DialogTitle className="font-display text-xl font-bold text-text">
          {phase.step === "naming"
            ? t(locale, "connect", "create.heading")
            : t(locale, "connect", "create.shownHeading")}
        </DialogTitle>
        <DialogDescription className="pt-2 pb-4 text-sm text-muted">
          {t(locale, "connect", "create.intro")}
        </DialogDescription>
        {phase.step === "naming" ? (
          <NamingStep
            locale={locale}
            name={name}
            error={error}
            pending={create.isPending}
            onNameChange={setName}
            onSubmit={submit}
          />
        ) : (
          <CreatedStep
            locale={locale}
            phase={phase}
            onConfirm={() => {
              handleOpenChange(false);
            }}
          />
        )}
      </DialogContent>
    </DialogRoot>
  );
}
