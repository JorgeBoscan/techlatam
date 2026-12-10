"use client";

import { type ReactElement, type Ref, useId, useState } from "react";

import { TOKEN_PLACEHOLDER } from "@/components/app/tokens/mcp-config";
import { SetupSteps } from "@/components/app/tokens/setup-steps";
import { TokenCopy } from "@/components/app/tokens/token-copy";
import { TokenOnceWarning } from "@/components/app/tokens/token-once-warning";
import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { useCreateToken } from "@/lib/queries/me";

import { FormCard, PrimaryButton, STEP_HEADING } from "./form-kit";
import { PromptBox } from "./prompt-box";

/** The website's own cap on a token's name, as in the creation dialog (the contract sets none). */
const MAX_NAME_LENGTH = 80;

interface CreatedToken {
  readonly token: string;
  readonly name: string;
}

/**
 * Step 1 of the panel: the token's name and "Create token", then, in the same place, the token (TokenShown's content:
 * the shown-once warning, the token and its copy button; no "Done" button). The form is not a `<form>` (it sits inside
 * onboarding's), so Enter in the name field creates the token and never submits the page's form.
 *
 * The token lives in the `created` state of the panel and nowhere else: not in storage, the URL, the query cache or a
 * log (`useCreateToken` removes its own mutation entry).
 */
function TokenStep({
  locale,
  created,
  onCreated,
}: {
  readonly locale: Locale;
  readonly created: CreatedToken | undefined;
  readonly onCreated: (created: CreatedToken) => void;
}): ReactElement {
  const fieldId = useId();
  const warningId = useId();
  const create = useCreateToken();
  const [name, setName] = useState("");
  const [error, setError] = useState<string | undefined>(undefined);

  function submit(): void {
    if (create.isPending) return;
    const trimmed = name.trim();
    if (trimmed === "") {
      setError(t(locale, "connect", "create.nameRequired"));
      return;
    }
    setError(undefined);
    create.mutate(
      { name: trimmed },
      {
        onSuccess: (made) => {
          onCreated({ token: made.token, name: made.name });
        },
        // Only a fixed string: a failed creation must not imply a token exists, and never carries the response.
        onError: () => {
          setError(t(locale, "connect", "create.failed"));
        },
      },
    );
  }

  return (
    <FormCard className="flex flex-col gap-4" data-testid="connect-step-token">
      <h3 className={STEP_HEADING}>{t(locale, "onboarding", "profile.connectStep1")}</h3>
      {created ? (
        <>
          <TokenOnceWarning locale={locale} id={warningId} />
          <TokenCopy locale={locale} token={created.token} name={created.name} />
        </>
      ) : (
        <>
          <Field id={fieldId} label={t(locale, "connect", "create.nameLabel")} error={error} required requiredMarker="">
            <Input
              data-testid="token-name"
              value={name}
              maxLength={MAX_NAME_LENGTH}
              placeholder={t(locale, "connect", "create.namePlaceholder")}
              aria-describedby={error ? `${fieldId}-help ${fieldId}-error` : `${fieldId}-help`}
              onChange={(event) => {
                setName(event.target.value);
              }}
              onKeyDown={(event) => {
                if (event.key !== "Enter" || event.nativeEvent.isComposing) return;
                // The page's own form must not submit (that is "Continue"): Enter here only creates the token.
                event.preventDefault();
                submit();
              }}
            />
          </Field>
          <p id={`${fieldId}-help`} className="m-0 text-[13px] leading-[1.6] text-muted">
            {t(locale, "connect", "create.nameDescription")}
          </p>
          <PrimaryButton
            type="button"
            data-testid="token-submit"
            aria-disabled={create.isPending}
            className="self-start"
            onClick={submit}
          >
            {create.isPending ? t(locale, "connect", "create.submitting") : t(locale, "connect", "create.submit")}
          </PrimaryButton>
        </>
      )}
    </FormCard>
  );
}

/**
 * "Connect your AI assistant" on onboarding step 1 and the Profile page (v0-36): three stacked cards like the paste
 * path's, with no link to the Connect page. 1. Create a token; 2. pick the assistant and copy its setup, which opens
 * on "Use a token" with the real token filled in once there is one (`key` remounts it, because it picks its mode only
 * on mount); 3. copy the prompt, the MCP variant that ends with the `set_profile` call, and press Continue.
 *
 * `error` is the page's "your assistant has not sent a complete profile yet" (discard dialog's pattern): an alert under
 * the panel, with `aria-invalid` and `aria-describedby` on the group. The page moves focus to the group's first control
 * through `ref`.
 */
export function ConnectPanel({
  locale,
  error,
  ref,
}: Readonly<{ locale: Locale; error?: string | undefined; ref?: Ref<HTMLFieldSetElement> }>): ReactElement {
  const errorId = useId();
  const [created, setCreated] = useState<CreatedToken | undefined>(undefined);
  return (
    <>
      <fieldset
        ref={ref}
        data-testid="connect-panel"
        className="m-0 flex min-w-0 flex-col gap-6 border-none p-0"
        aria-invalid={error ? true : undefined}
        aria-describedby={error ? errorId : undefined}
      >
        <legend className="sr-only">{t(locale, "onboarding", "profile.methodConnect")}</legend>
        <h2 className="sr-only">{t(locale, "onboarding", "profile.methodConnect")}</h2>
        <TokenStep locale={locale} created={created} onCreated={setCreated} />
        <FormCard className="flex flex-col gap-3" data-testid="connect-step-setup">
          <h3 className={STEP_HEADING}>{t(locale, "onboarding", "profile.connectStep2")}</h3>
          <SetupSteps
            key={created?.token ?? TOKEN_PLACEHOLDER}
            locale={locale}
            token={created?.token ?? TOKEN_PLACEHOLDER}
            className="gap-3"
            intro={(mode) =>
              mode === "token" ? (
                <p className="m-0 text-sm leading-[1.6] text-muted">
                  {t(locale, "connect", created ? "setup.filledIntro" : "setup.placeholderIntro")}
                </p>
              ) : null
            }
          />
        </FormCard>
        <PromptBox
          locale={locale}
          variant="mcp"
          heading={t(locale, "onboarding", "profile.connectStep3")}
          intro={t(locale, "onboarding", "profile.connectPromptIntro")}
        />
      </fieldset>
      {error && (
        <p id={errorId} role="alert" className="m-0 text-sm text-danger">
          {error}
        </p>
      )}
    </>
  );
}
