"use client";

import { useMutationState } from "@tanstack/react-query";
import { type ReactElement, useRef, useState } from "react";

import { DIALOG_PRIMARY_BUTTON, DIALOG_SECONDARY_BUTTON, PAGE_SECONDARY_BUTTON } from "@/components/ui/button-classes";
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
import { t, tPlural } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { ApiError, type ErrorResponse } from "@/lib/api-client";
import { REFRESH_KEY, type SettingsRefreshResult, useRefreshSettings } from "@/lib/queries/admin";

/**
 * The Overview's "Refresh configuration" button and its confirm dialog (v1-71). No render draws either: the button is
 * the page secondary button ("Resume service" beside it) and the dialog is the Re-run dialog's frame (480 px card, full
 * screen on a phone, title with the 44 px close button, one-sentence body, Cancel then the accent action). Confirm
 * closes the dialog; the answer shows in `RefreshResult` under the header row, until the next press.
 */
export function RefreshConfig({ locale }: { readonly locale: Locale }): ReactElement {
  const [open, setOpen] = useState(false);
  const trigger = useRef<HTMLButtonElement>(null);
  const refresh = useRefreshSettings();
  return (
    <>
      <button
        ref={trigger}
        type="button"
        className={PAGE_SECONDARY_BUTTON}
        aria-disabled={refresh.isPending || undefined}
        onClick={() => {
          if (!refresh.isPending) setOpen(true);
        }}
      >
        {t(locale, "admin", refresh.isPending ? "refresh.pending" : "refresh.button")}
      </button>
      <DialogRoot open={open} onOpenChange={setOpen}>
        <DialogContent
          maxWidth={480}
          onCloseAutoFocus={(event) => {
            event.preventDefault();
            trigger.current?.focus();
          }}
        >
          <DialogHeader>
            <DialogTitle className="min-w-0 [overflow-wrap:break-word]">
              {t(locale, "admin", "refresh.dialog.title")}
            </DialogTitle>
            <DialogCloseButton label={t(locale, "admin", "refresh.dialog.close")} />
          </DialogHeader>
          <DialogDescription className="text-[14px]!">{t(locale, "admin", "refresh.dialog.body")}</DialogDescription>
          <DialogFooter>
            <DialogClose type="button" className={DIALOG_SECONDARY_BUTTON}>
              {t(locale, "admin", "refresh.dialog.cancel")}
            </DialogClose>
            <button
              type="button"
              className={DIALOG_PRIMARY_BUTTON}
              onClick={() => {
                setOpen(false);
                if (!refresh.isPending) refresh.mutate();
              }}
            >
              {t(locale, "admin", "refresh.dialog.confirm")}
            </button>
          </DialogFooter>
        </DialogContent>
      </DialogRoot>
    </>
  );
}

const ERROR = "m-0 text-[14px] leading-[1.6] text-danger";

/** `github:<sha>` as its first 7 characters; any other shape as given, cut to 40. */
function shortOrigin(origin: string): string {
  const sha = /^github:([0-9a-f]{7,64})$/i.exec(origin)?.[1];
  return sha ? sha.slice(0, 7) : origin.slice(0, 40);
}

function Done({ locale, result }: { readonly locale: Locale; readonly result: SettingsRefreshResult }): ReactElement {
  return (
    <p
      role="status"
      className="m-0 rounded-xl bg-accent-soft px-4 py-3 text-[14px] leading-[1.6] font-semibold text-accent-text"
    >
      {t(locale, "admin", result.outcome === "activated" ? "refresh.activated" : "refresh.unchanged", {
        sha: shortOrigin(result.origin),
        files: tPlural(locale, "admin", "refresh.fileCount", result.files),
      })}
    </p>
  );
}

function Invalid({ locale, error }: { readonly locale: Locale; readonly error: ApiError }): ReactElement {
  const details = (error.body as ErrorResponse | undefined)?.error.details ?? [];
  return (
    <div role="alert" className="flex flex-col gap-2">
      <p className={ERROR}>{t(locale, "admin", "refresh.error.invalid")}</p>
      <ul className="m-0 flex list-none flex-col gap-1 p-0 text-[13px] leading-[1.5] text-danger">
        {details.map((d) => (
          <li key={`${d.file}|${d.path}|${d.rule}`} className="break-words">
            {t(locale, "admin", "refresh.error.detail", { file: d.file, path: d.path, rule: d.rule })}
          </li>
        ))}
      </ul>
    </div>
  );
}

/** The sentence for a failed refresh, `undefined` when the second-factor gate takes over instead. */
function failureText(locale: Locale, error: unknown): string | undefined {
  const noAnswer = t(locale, "admin", "refresh.error.noAnswer"); // the request never got an answer, or not from the API
  if (!(error instanceof ApiError)) return noAnswer;
  if (error.status === 403) {
    return error.code.startsWith("second_factor_") ? undefined : t(locale, "admin", "refresh.error.forbidden");
  }
  if (error.status === 429) return t(locale, "admin", "refresh.error.rateLimited");
  if (error.status === 501) return t(locale, "admin", "refresh.error.notConfigured");
  // A JSON body is the server's own fixed sentence; anything else (a proxy's page) is no answer at all.
  return error.body === undefined ? noAnswer : error.message;
}

/** What the latest press said, under the header row: the activated line, or why not. Nothing before the first press. */
export function RefreshResult({ locale }: { readonly locale: Locale }): ReactElement | null {
  const latest = useMutationState({
    filters: { mutationKey: REFRESH_KEY },
    select: (m) => ({
      status: m.state.status,
      data: m.state.data as SettingsRefreshResult | undefined,
      error: m.state.error,
    }),
  }).at(-1);
  if (latest?.status === "success" && latest.data) return <Done locale={locale} result={latest.data} />;
  if (latest?.status !== "error") return null;
  if (latest.error instanceof ApiError && latest.error.status === 422)
    return <Invalid locale={locale} error={latest.error} />;
  const text = failureText(locale, latest.error);
  return text ? (
    <p role="alert" className={ERROR}>
      {text}
    </p>
  ) : null;
}
