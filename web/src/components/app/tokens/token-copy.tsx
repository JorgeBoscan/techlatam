"use client";

import { type ReactElement, useRef, useState } from "react";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

type CopyState = "idle" | "copied" | "failed";

const BUTTON =
  "inline-flex h-[46px] cursor-pointer items-center gap-2 rounded-[10px] border px-4 text-[14px] font-semibold " +
  "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent-text";

/**
 * The token and its one copy button (TokenShown.dc.html: a `panel` box with the value in mono, and "Copy token", which
 * becomes a `line`-bordered "Copied" in `accent-text`).
 *
 * The token is a prop rendered as text and written to the clipboard on a click: never logged, never stored, never put
 * in an attribute, a URL or an error message. The design swaps the button for a `span`; this keeps the same `<button>`
 * restyled instead, so a keyboard user who pressed it is not dropped out of the focus trap when it would vanish. A
 * visually hidden live region announces the result.
 *
 * Clipboard access needs a user gesture and can be denied (or be absent on an insecure origin). A copy button that
 * silently fails is worse than none for a secret shown once, so a failure selects the value and says how to copy it.
 */
export function TokenCopy({
  locale,
  token,
  name,
}: {
  readonly locale: Locale;
  readonly token: string;
  readonly name: string;
}): ReactElement {
  const [state, setState] = useState<CopyState>("idle");
  const valueRef = useRef<HTMLElement>(null);

  async function copy(): Promise<void> {
    try {
      await navigator.clipboard.writeText(token);
      setState("copied");
    } catch {
      const selection = window.getSelection();
      if (valueRef.current && selection) {
        const range = document.createRange();
        range.selectNodeContents(valueRef.current);
        selection.removeAllRanges();
        selection.addRange(range);
      }
      setState("failed");
    }
  }

  const copied = state === "copied";
  return (
    <div className="flex flex-col gap-1.5">
      <span className="text-[13px] font-semibold">{t(locale, "connect", "create.shownIntro", { name })}</span>
      <div className="flex flex-wrap items-center gap-2.5">
        <code
          ref={valueRef}
          data-testid="token-value"
          className="min-w-0 flex-[1_1_260px] rounded-[10px] border border-border bg-panel px-3.5 py-3 font-mono text-[14px] break-all text-text"
        >
          {token}
        </code>
        <button
          type="button"
          data-testid="token-value-copy"
          onClick={() => {
            void copy();
          }}
          className={`${BUTTON} ${copied ? "border-border bg-transparent text-accent-text" : "border-accent bg-accent text-on-accent"}`}
        >
          <svg
            aria-hidden="true"
            width="16"
            height="16"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            strokeWidth={copied ? 2.4 : 2}
            strokeLinecap={copied ? "round" : undefined}
            strokeLinejoin="round"
          >
            {copied ? (
              <path d="M5 12l5 5L20 7" />
            ) : (
              <>
                <rect x="9" y="9" width="11" height="11" rx="2" />
                <path d="M5 15V5a2 2 0 0 1 2-2h8" />
              </>
            )}
          </svg>
          {copied ? t(locale, "connect", "setup.copied") : t(locale, "connect", "create.copyToken")}
        </button>
      </div>
      <p
        role="status"
        data-testid="token-value-status"
        className={state === "failed" ? "m-0 text-[13px] text-muted" : "sr-only"}
      >
        {state === "failed" && t(locale, "connect", "setup.copyFailed")}
        {copied && t(locale, "connect", "setup.copied")}
      </p>
    </div>
  );
}
