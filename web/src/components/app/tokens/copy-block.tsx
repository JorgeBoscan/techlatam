"use client";

import { type ReactElement, useRef, useState } from "react";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import { SECONDARY_BUTTON } from "./button-classes";

/**
 * A selectable, copyable block of configuration text with a copy button
 * (T088). No syntax highlighting: a highlighter would be a third-party
 * script, which the strict CSP forbids (web/AGENTS.md), and plain
 * monospace text stays selectable and copyable by hand.
 *
 * Clipboard access needs a user gesture and can still be denied. A copy
 * button that silently fails is worse than none when the text is a
 * secret shown once, so a denial selects the block and says how to copy
 * it manually (T088 edge case).
 */
export function CopyBlock({
  locale,
  code,
  testId,
}: {
  readonly locale: Locale;
  readonly code: string;
  readonly testId: string;
}): ReactElement {
  const [state, setState] = useState<"idle" | "copied" | "failed">("idle");
  const blockRef = useRef<HTMLPreElement>(null);

  function selectBlock(): void {
    const node = blockRef.current;
    const selection = window.getSelection();
    if (!node || !selection) return;
    const range = document.createRange();
    range.selectNodeContents(node);
    selection.removeAllRanges();
    selection.addRange(range);
  }

  async function copy(): Promise<void> {
    try {
      // `navigator.clipboard` is absent entirely on an insecure origin,
      // which must land in the same visible fallback as a denial.
      await navigator.clipboard.writeText(code);
      setState("copied");
    } catch {
      selectBlock();
      setState("failed");
    }
  }

  return (
    <div className="flex flex-col gap-2">
      {/* The token value must never leave this component's props: it is
          rendered as text and copied, never logged and never stored. */}
      <pre
        ref={blockRef}
        data-testid={testId}
        className="overflow-x-auto rounded-[10px] border border-border bg-chip p-3 font-mono text-[13px] text-text"
      >
        <code>{code}</code>
      </pre>
      <div className="flex flex-wrap items-center gap-2">
        <button
          type="button"
          data-testid={`${testId}-copy`}
          onClick={() => {
            void copy();
          }}
          className={SECONDARY_BUTTON}
        >
          {state === "copied" ? t(locale, "connect", "setup.copied") : t(locale, "connect", "setup.copy")}
        </button>
        <p role="status" data-testid={`${testId}-status`} className="text-sm text-muted">
          {state === "failed" && t(locale, "connect", "setup.copyFailed")}
        </p>
      </div>
    </div>
  );
}
