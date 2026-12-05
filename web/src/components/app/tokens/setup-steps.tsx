"use client";

import type { ReactElement } from "react";

import { TabsContent, TabsList, TabsRoot, TabsTrigger } from "@/components/ui/tabs";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import { CodeBlock } from "./code-block";
import { type ClientSetup, clientSetups } from "./mcp-config";

/**
 * The per-client setup steps (T088, SetupSteps.dc.html and TokenShown.dc.html), in both variants (F1 and FR-045).
 * **One component, one `token` prop**: the creation flow passes the real value, the Connect page passes
 * `TOKEN_PLACEHOLDER`, and the instructions are therefore identical by construction rather than by review.
 *
 * Tabs come from the `segmentedFill` primitive, so arrow-key navigation and the `aria-selected` announcement are
 * Radix's. Tabs are located by `data-testid`, never by their label, because the labels are translated.
 */
function ClientPanel({ locale, setup }: { readonly locale: Locale; readonly setup: ClientSetup }): ReactElement {
  return (
    <TabsContent value={setup.id} className="flex flex-col gap-2.5 pt-0!">
      <p className="m-0 text-sm leading-[1.6] text-muted">{t(locale, "connect", `setup.${setup.id}.intro`)}</p>
      <CodeBlock code={setup.code} testId={`setup-code-${setup.id}`} />
      {setup.envCode !== undefined && (
        <>
          <p className="m-0 text-sm leading-[1.6] text-muted">{t(locale, "connect", "setup.envNote")}</p>
          <CodeBlock code={setup.envCode} testId={`setup-env-${setup.id}`} />
        </>
      )}
      {setup.id === "codex" && (
        <p className="m-0 text-[13px] leading-[1.6] text-muted">{t(locale, "connect", "setup.chatgptWebNote")}</p>
      )}
    </TabsContent>
  );
}

/** The tab row and one panel per assistant. `className` sets the gap to the dialog's neighbours (12 or 18 px). */
export function SetupSteps({
  locale,
  token,
  className,
}: {
  readonly locale: Locale;
  readonly token: string;
  readonly className: string;
}): ReactElement {
  const setups = clientSetups(token);

  return (
    <TabsRoot defaultValue={setups[0]?.id} className={`flex flex-col ${className}`}>
      <TabsList variant="segmentedFill" aria-label={t(locale, "connect", "setup.tablistLabel")}>
        {setups.map((setup) => (
          <TabsTrigger key={setup.id} value={setup.id} data-testid={`setup-tab-${setup.id}`}>
            {t(locale, "connect", `setup.${setup.id}.tab`)}
          </TabsTrigger>
        ))}
      </TabsList>
      {setups.map((setup) => (
        <ClientPanel key={setup.id} locale={locale} setup={setup} />
      ))}
    </TabsRoot>
  );
}

/** "Then ask your assistant: ..." under the panels, in both dialogs (14 px, `muted`). */
export function SetupAsk({ locale }: { readonly locale: Locale }): ReactElement {
  return <p className="m-0 text-sm leading-[1.6] text-muted">{t(locale, "connect", "setup.ask")}</p>;
}
