"use client";

import type { ReactElement } from "react";

import { DIALOG_PRIMARY_BUTTON } from "@/components/ui/button-classes";
import { DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import { SetupAsk, SetupSteps } from "./setup-steps";
import { TokenCopy } from "./token-copy";

/**
 * "Copy your token" (TokenShown.dc.html): the one place in the product that displays a secret.
 *
 * Only one way out, "Done, I copied it": there is no close button, an outside click does not close it
 * (`dismissible={false}`) and Escape is swallowed here, because losing a secret to a stray key press is not
 * recoverable (docs/design/design-system.md: "A dialog that shows a secret once has no close button"). The way out is
 * the last control in the tab order, so a keyboard user is never trapped.
 *
 * The token and the name are props of this component and nothing else: not in the query cache, not in storage, not in
 * the URL, and never in a log or an error report.
 */
export function TokenShown({
  locale,
  token,
  name,
  onDone,
}: {
  readonly locale: Locale;
  readonly token: string;
  readonly name: string;
  readonly onDone: () => void;
}): ReactElement {
  return (
    <DialogContent
      maxWidth={720}
      dismissible={false}
      aria-describedby="token-once-warning"
      onEscapeKeyDown={(event) => {
        event.preventDefault();
      }}
    >
      <DialogHeader>
        <DialogTitle>{t(locale, "connect", "create.shownHeading")}</DialogTitle>
      </DialogHeader>
      <div
        id="token-once-warning"
        role="note"
        data-testid="token-once-warning"
        className="flex items-start gap-2.5 rounded-[10px] bg-warning-soft px-3.5 py-3 text-[14px] leading-normal text-text"
      >
        <strong className="flex-none">{t(locale, "connect", "create.onceStrong")}</strong>
        <span>{t(locale, "connect", "create.onceWarning")}</span>
      </div>
      <TokenCopy locale={locale} token={token} name={name} />
      <section className="flex flex-col gap-3 border-t border-border pt-1">
        <div className="flex flex-col gap-1 pt-3.5">
          <h3 className="m-0 font-display text-lg leading-[1.2] font-bold tracking-[-0.01em]">
            {t(locale, "connect", "setup.heading")}
          </h3>
          <p className="m-0 text-sm leading-[1.6] text-muted">{t(locale, "connect", "setup.filledIntro")}</p>
        </div>
        <SetupSteps locale={locale} token={token} className="gap-3" />
      </section>
      <SetupAsk locale={locale} />
      <div className="flex flex-wrap items-center justify-end gap-3">
        <button type="button" data-testid="token-confirm" onClick={onDone} className={DIALOG_PRIMARY_BUTTON}>
          {t(locale, "connect", "create.confirm")}
        </button>
      </div>
    </DialogContent>
  );
}
