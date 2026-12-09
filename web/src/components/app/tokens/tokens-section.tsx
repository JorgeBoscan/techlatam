"use client";

import { type ReactElement, useState } from "react";

import { DIALOG_PRIMARY_BUTTON, DIALOG_SECONDARY_BUTTON, PAGE_SECONDARY_BUTTON } from "@/components/ui/button-classes";
import {
  DialogCloseButton,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogRoot,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import { CreateTokenDialog } from "./create-dialog";
import { TOKEN_PLACEHOLDER } from "./mcp-config";
import { TOKENS_HEADING_ID } from "./revoke-dialog";
import { SetupAsk, SetupSteps } from "./setup-steps";
import { TokenList } from "./token-list";

/**
 * The placeholder variant of the setup steps (FR-045, SetupSteps.dc.html): the same component the creation flow uses,
 * with the literal `YOUR_TOKEN` in place of a value. Reachable at any time, so a user who still has their token can
 * set up another client without creating a new one. "Create a token" hands over to the creation dialog.
 */
function SetupStepsDialog({
  locale,
  open,
  onOpenChange,
  onCreate,
}: {
  readonly locale: Locale;
  readonly open: boolean;
  readonly onOpenChange: (open: boolean) => void;
  readonly onCreate: () => void;
}): ReactElement {
  return (
    <DialogRoot open={open} onOpenChange={onOpenChange}>
      <DialogTrigger data-testid="setup-steps-trigger" className={PAGE_SECONDARY_BUTTON}>
        {t(locale, "connect", "setup.trigger")}
      </DialogTrigger>
      <DialogContent maxWidth={720}>
        <DialogHeader>
          <DialogTitle>{t(locale, "connect", "setup.heading")}</DialogTitle>
          <DialogCloseButton label={t(locale, "connect", "setup.closeLabel")} />
        </DialogHeader>
        <SetupSteps
          locale={locale}
          token={TOKEN_PLACEHOLDER}
          className="gap-[18px]"
          intro={(mode) =>
            // "Replace YOUR_TOKEN" only makes sense with a token; under Sign in the panel has its own intro. The
            // dialog still needs a description, so the screen-reader one stands in.
            mode === "token" ? (
              <DialogDescription>{t(locale, "connect", "setup.placeholderIntro")}</DialogDescription>
            ) : (
              <DialogDescription className="sr-only">{t(locale, "connect", "setup.pickIntro")}</DialogDescription>
            )
          }
        />
        <SetupAsk locale={locale} />
        <DialogFooter>
          <button type="button" data-testid="setup-create-token" onClick={onCreate} className={DIALOG_SECONDARY_BUTTON}>
            {t(locale, "connect", "create.trigger")}
          </button>
          <button
            type="button"
            data-testid="setup-close"
            onClick={() => {
              onOpenChange(false);
            }}
            className={DIALOG_PRIMARY_BUTTON}
          >
            {t(locale, "connect", "setup.close")}
          </button>
        </DialogFooter>
      </DialogContent>
    </DialogRoot>
  );
}

/** "Your tokens" (ConnectAI.dc.html `#tokens`, FR-042's token section, FR-044): the card, its list and the two dialogs. */
export function TokensSection({ locale }: { readonly locale: Locale }): ReactElement {
  const [setupOpen, setSetupOpen] = useState(false);
  const [createOpen, setCreateOpen] = useState(false);

  return (
    <section
      id="tokens"
      className="flex scroll-mt-[84px] flex-col gap-2.5 rounded-2xl border border-border bg-surface px-5 pt-5 pb-2"
    >
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2
          id={TOKENS_HEADING_ID}
          tabIndex={-1}
          className="m-0 font-display text-xl leading-[1.2] font-bold tracking-[-0.01em]"
        >
          {t(locale, "connect", "tokens.heading")}
        </h2>
        <div className="flex flex-wrap gap-2">
          <SetupStepsDialog
            locale={locale}
            open={setupOpen}
            onOpenChange={setSetupOpen}
            onCreate={() => {
              setSetupOpen(false);
              setCreateOpen(true);
            }}
          />
          <CreateTokenDialog locale={locale} open={createOpen} onOpenChange={setCreateOpen} />
        </div>
      </div>
      <TokenList locale={locale} />
    </section>
  );
}
