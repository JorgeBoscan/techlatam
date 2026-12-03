"use client";

import type { ReactElement } from "react";

import { TabsContent, TabsList, TabsRoot, TabsTrigger } from "@/components/ui/tabs";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import { CopyBlock } from "./copy-block";
import { type ClientSetup, clientSetups } from "./mcp-config";

/**
 * The per-client setup steps (T088), in both variants (F1 and FR-045).
 * **One component, one `token` prop**: the dialog passes the real value,
 * the Connect page passes `TOKEN_PLACEHOLDER`, and the instructions are
 * therefore identical by construction rather than by review.
 *
 * Tabs come from WP05's primitive, so arrow-key navigation and the
 * `aria-selected` announcement are Radix's, not re-implemented here.
 * Tabs are located by `data-testid`, never by their label, because the
 * labels are translated.
 */
function ClientPanel({ locale, setup }: { readonly locale: Locale; readonly setup: ClientSetup }): ReactElement {
  return (
    <TabsContent value={setup.id} className="flex flex-col gap-3">
      <p className="text-sm text-text">{t(locale, "connect", `setup.${setup.id}.intro`)}</p>
      <CopyBlock locale={locale} code={setup.code} testId={`setup-code-${setup.id}`} />
      {setup.envCode !== undefined && (
        <>
          <p className="text-sm text-text">{t(locale, "connect", "setup.envNote")}</p>
          <CopyBlock locale={locale} code={setup.envCode} testId={`setup-env-${setup.id}`} />
        </>
      )}
      {setup.id === "chatgpt" && <p className="text-sm text-muted">{t(locale, "connect", "setup.chatgptWebNote")}</p>}
      <p className="text-sm text-muted">{t(locale, "connect", "setup.ask")}</p>
    </TabsContent>
  );
}

export function SetupSteps({ locale, token }: { readonly locale: Locale; readonly token: string }): ReactElement {
  const setups = clientSetups(token);

  return (
    <TabsRoot defaultValue={setups[0]?.id} className="flex flex-col gap-3">
      <TabsList className="flex-wrap" aria-label={t(locale, "connect", "setup.heading")}>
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
