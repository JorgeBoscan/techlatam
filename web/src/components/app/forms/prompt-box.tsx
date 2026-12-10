"use client";

import { type ReactElement, useEffect, useRef, useState } from "react";

import { CodeBlock } from "@/components/app/tokens/code-block";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import prompts from "@/lib/mcp-prompt.json";

import { CARD_HEADING, FormCard, STEP_HEADING } from "./form-kit";

type CopyState = "idle" | "copied" | "failed";

/** How long the button says "Copied" before it offers to copy again. */
const COPIED_MS = 2000;

const BUTTON =
  "inline-flex min-h-11 cursor-pointer items-center gap-2 self-start rounded-[10px] border px-4 text-[14px] " +
  "font-semibold focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent-text";

/**
 * The prompt that turns a CV into a profile, with a Copy button (v0-29), on onboarding step 1's "Paste a profile" and
 * the Profile page's paste card. The text is the MCP `profile_from_cv` prompt's shared body with the paste ending (reply
 * with the JSON only, since a plain chat has no set_profile tool), generated at build time from the files the server
 * embeds (`scripts/write-mcp-prompt.ts`). The box shows the page's language (v0-37: en, es and pt files, each kept once).
 * Built from the design system's card, code block and the token's copy button.
 *
 * Copying can be denied (or the clipboard absent on an insecure origin): then the prompt is selected and the box says
 * to copy it by hand.
 */
export function PromptBox({
  locale,
  variant = "paste",
  heading,
  intro,
}: {
  readonly locale: Locale;
  /** `mcp` ends with "call set_profile" (a connected assistant has the tool); `paste` asks for the JSON only. */
  readonly variant?: "paste" | "mcp";
  /** A numbered step's own heading (an h3, 18 px); without it the card's own title is the h2. */
  readonly heading?: string;
  readonly intro?: string;
}): ReactElement {
  // eslint-disable-next-line security/detect-object-injection -- locale is the closed Locale union, never input
  const texts = prompts[locale];
  const prompt = variant === "mcp" ? texts.mcpPrompt : texts.pastePrompt;
  const [state, setState] = useState<CopyState>("idle");
  const boxRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (state !== "copied") return undefined;
    const timer = setTimeout(() => {
      setState("idle");
    }, COPIED_MS);
    return () => {
      clearTimeout(timer);
    };
  }, [state]);

  async function copy(): Promise<void> {
    try {
      await navigator.clipboard.writeText(prompt);
      setState("copied");
    } catch {
      const code = boxRef.current?.querySelector("code");
      const selection = window.getSelection();
      if (code && selection) {
        const range = document.createRange();
        range.selectNodeContents(code);
        selection.removeAllRanges();
        selection.addRange(range);
      }
      setState("failed");
    }
  }

  const copied = state === "copied";
  return (
    <FormCard className="flex flex-col gap-3" data-testid="prompt-box">
      {heading === undefined ? (
        <h2 className={CARD_HEADING}>{t(locale, "onboarding", "promptBox.title")}</h2>
      ) : (
        <h3 className={STEP_HEADING}>{heading}</h3>
      )}
      <p className="m-0 text-sm leading-[1.6] text-muted">{intro ?? t(locale, "onboarding", "promptBox.intro")}</p>
      <div ref={boxRef} className="[&_pre]:whitespace-pre-wrap">
        <CodeBlock code={prompt} testId="prompt-box-text" />
      </div>
      <button
        type="button"
        onClick={() => {
          void copy();
        }}
        className={`${BUTTON} ${copied ? "border-border bg-transparent text-accent-text" : "border-accent bg-accent text-on-accent"}`}
      >
        {copied ? t(locale, "onboarding", "promptBox.copied") : t(locale, "onboarding", "promptBox.copy")}
      </button>
      <p role="status" className={state === "failed" ? "m-0 text-[13px] text-muted" : "sr-only"}>
        {state === "failed" && t(locale, "onboarding", "promptBox.failed")}
        {copied && t(locale, "onboarding", "promptBox.copied")}
      </p>
    </FormCard>
  );
}
