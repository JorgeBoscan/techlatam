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
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import { SECONDARY_BUTTON } from "./button-classes";
import { CreateTokenDialog } from "./create-dialog";
import { TOKEN_PLACEHOLDER } from "./mcp-config";
import { SetupSteps } from "./setup-steps";
import { TokenList } from "./token-list";

/**
 * The placeholder variant of the setup steps (FR-045): the same
 * component the creation dialog uses, with the literal `YOUR_TOKEN` in
 * place of a value. Reachable at any time, so a user who still has their
 * token can set up another client without creating a new one.
 */
function SetupStepsDialog({ locale }: { readonly locale: Locale }): ReactElement {
  const [open, setOpen] = useState(false);
  return (
    <DialogRoot open={open} onOpenChange={setOpen}>
      <DialogTrigger data-testid="setup-steps-trigger" className={SECONDARY_BUTTON}>
        {t(locale, "connect", "setup.trigger")}
      </DialogTrigger>
      <DialogContent className="sm:max-w-2xl">
        <DialogTitle className="font-display text-xl font-bold text-text">
          {t(locale, "connect", "setup.heading")}
        </DialogTitle>
        <DialogDescription className="pt-2 pb-4 text-sm text-muted">
          {t(locale, "connect", "setup.placeholderIntro")}
        </DialogDescription>
        <SetupSteps locale={locale} token={TOKEN_PLACEHOLDER} />
        <div className="flex justify-end pt-4">
          <DialogClose className={SECONDARY_BUTTON}>{t(locale, "connect", "setup.close")}</DialogClose>
        </div>
      </DialogContent>
    </DialogRoot>
  );
}

/** "Your tokens" (FR-042's token section, FR-044): the list and the two dialogs that act on it. */
export function TokensSection({ locale }: { readonly locale: Locale }): ReactElement {
  return (
    <section id="tokens" className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 className="font-display text-2xl font-bold text-text">{t(locale, "connect", "tokens.heading")}</h2>
        <div className="flex flex-wrap gap-2">
          <SetupStepsDialog locale={locale} />
          <CreateTokenDialog locale={locale} />
        </div>
      </div>
      <TokenList locale={locale} />
    </section>
  );
}
