"use client";

import { type ReactElement, type ReactNode, useId, useState } from "react";

import { TabsContent, TabsList, TabsRoot, TabsTrigger } from "@/components/ui/tabs";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import { CodeBlock } from "./code-block";
import { type ClientId, type ClientSetup, clientSetups, MCP_SERVER_URL, TOKEN_PLACEHOLDER } from "./mcp-config";

/**
 * The per-client setup steps (T088, SetupSteps.dc.html and TokenShown.dc.html), in both variants (F1 and FR-045).
 * **One component, one `token` prop**: the creation flow passes the real value, the Connect page passes
 * `TOKEN_PLACEHOLDER`, and the instructions are therefore identical by construction rather than by review.
 *
 * Tabs come from the `segmentedFill` primitive, so arrow-key navigation and the `aria-selected` announcement are
 * Radix's. Tabs are located by `data-testid`, never by their label, because the labels are translated.
 */
export type Mode = "signIn" | "token";

/** The clients that can connect by signing in. Claude Code and Cursor stay token-only (follow-up A8). */
const SIGN_IN_CLIENTS: ReadonlySet<ClientId> = new Set<ClientId>(["claudeDesktop", "codex", "other"]);

// Where Claude's custom connectors are added, on the web; the desktop and mobile apps share them (v0-29, checked against
// claude.com/docs/connectors/custom/add-unlisted on 2026-12-09). The step text names it; it is drawn as a link.
const CLAUDE_CONNECTORS = "claude.ai/customize/connectors";

/** A step's text, with the Claude connectors address (when it names it) as a link. */
function StepText({ text }: { readonly text: string }): ReactElement {
  const [before, after] = text.split(CLAUDE_CONNECTORS);
  return (
    <p className="m-0 text-sm leading-[1.6] text-muted">
      {before}
      {after !== undefined && (
        <>
          <a href={`https://${CLAUDE_CONNECTORS}`} className="text-accent-text underline">
            {CLAUDE_CONNECTORS}
          </a>
          {after}
        </>
      )}
    </p>
  );
}

/** The token instructions: unchanged from before the sign-in option, so the two variants stay identical by construction. */
function TokenContent({ locale, setup }: { readonly locale: Locale; readonly setup: ClientSetup }): ReactElement {
  return (
    <>
      <StepText text={t(locale, "connect", `setup.${setup.id}.intro`)} />
      <CodeBlock code={setup.code} testId={`setup-code-${setup.id}`} />
      {setup.envCode !== undefined && (
        <>
          <p className="m-0 text-sm leading-[1.6] text-muted">{t(locale, "connect", "setup.envNote")}</p>
          <CodeBlock code={setup.envCode} testId={`setup-env-${setup.id}`} />
        </>
      )}
    </>
  );
}

/** Sign in (URL only): what to do in the client, the URL to copy and where the connection shows up afterwards. */
function SignInContent({ locale, id }: { readonly locale: Locale; readonly id: ClientId }): ReactElement {
  return (
    <>
      <StepText text={t(locale, "connect", `setup.signIn.${signInKey(id)}`)} />
      <CodeBlock code={MCP_SERVER_URL} testId={`setup-url-${id}`} />
      <p className="m-0 text-[13px] leading-[1.6] text-muted">{t(locale, "connect", "setup.signIn.note")}</p>
    </>
  );
}

function signInKey(id: ClientId): "claudeDesktop" | "codex" | "other" {
  return id === "claudeDesktop" || id === "codex" ? id : "other";
}

const MODE_SEGMENT = [
  "inline-flex min-h-11 cursor-pointer items-center rounded-lg px-3 text-sm font-semibold text-muted",
  "has-checked:bg-surface has-checked:text-text has-checked:shadow-[0_1px_2px_0] has-checked:shadow-inverse/12",
  "has-focus-visible:outline-2 has-focus-visible:outline-offset-2 has-focus-visible:outline-accent-text",
].join(" ");

/**
 * "Sign in (URL only)" | "Use a token": a native radio group drawn as the `segmented` group of the Applications
 * List/Board switch (same panel fill, 1 px line, radius 12, surface-and-shadow selected segment). Radios, not nested
 * tabs, so the assistant tabs stay the only `tab` and `tabpanel` in the dialog. One choice for all panels, so it
 * survives a tab change; arrow keys and the checked state are the browser's own.
 */
function ModeChoice({
  locale,
  id,
  mode,
  onMode,
}: {
  readonly locale: Locale;
  readonly id: ClientId;
  readonly mode: Mode;
  readonly onMode: (mode: Mode) => void;
}): ReactElement {
  const group = useId();
  const options: readonly Mode[] = ["signIn", "token"];
  return (
    <fieldset className="m-0 min-w-0 self-start border-0 p-0">
      <legend className="sr-only">{t(locale, "connect", "setup.mode.label")}</legend>
      <div className="inline-flex gap-0.5 rounded-[12px] border border-border bg-panel p-1">
        {options.map((option) => (
          <label key={option} className={MODE_SEGMENT} data-testid={`setup-mode-${option}-${id}`}>
            <input
              type="radio"
              name={`${group}-${id}`}
              className="sr-only"
              checked={mode === option}
              onChange={() => {
                onMode(option);
              }}
            />
            {t(locale, "connect", `setup.mode.${option}`)}
          </label>
        ))}
      </div>
    </fieldset>
  );
}

function ClientPanel({
  locale,
  setup,
  mode,
  onMode,
}: {
  readonly locale: Locale;
  readonly setup: ClientSetup;
  readonly mode: Mode;
  readonly onMode: (mode: Mode) => void;
}): ReactElement {
  return (
    <TabsContent value={setup.id} className="flex flex-col gap-2.5 pt-0!">
      {SIGN_IN_CLIENTS.has(setup.id) && <ModeChoice locale={locale} id={setup.id} mode={mode} onMode={onMode} />}
      {SIGN_IN_CLIENTS.has(setup.id) && mode === "signIn" ? (
        <SignInContent locale={locale} id={setup.id} />
      ) : (
        <TokenContent locale={locale} setup={setup} />
      )}
    </TabsContent>
  );
}

/**
 * The tab row and one panel per assistant. `className` sets the gap to the dialog's neighbours (12 or 18 px). The
 * Connect page passes the placeholder and opens on "Sign in"; the creation dialog passes the real token and opens on
 * "Use a token", so the person who just made one sees it in place (FR-016).
 */
export function SetupSteps({
  locale,
  token,
  className,
  intro,
}: {
  readonly locale: Locale;
  readonly token: string;
  readonly className: string;
  /** Text above the tabs that depends on the option chosen (the Connect page's "Replace YOUR_TOKEN" line). */
  readonly intro?: (mode: Mode) => ReactNode;
}): ReactElement {
  const setups = clientSetups(token);
  const [mode, setMode] = useState<Mode>(token === TOKEN_PLACEHOLDER ? "signIn" : "token");

  return (
    <TabsRoot defaultValue={setups[0]?.id} className={`flex flex-col ${className}`}>
      {intro?.(mode)}
      <TabsList variant="segmentedFill" aria-label={t(locale, "connect", "setup.tablistLabel")}>
        {setups.map((setup) => (
          <TabsTrigger key={setup.id} value={setup.id} data-testid={`setup-tab-${setup.id}`}>
            {t(locale, "connect", `setup.${setup.id}.tab`)}
          </TabsTrigger>
        ))}
      </TabsList>
      {setups.map((setup) => (
        <ClientPanel key={setup.id} locale={locale} setup={setup} mode={mode} onMode={setMode} />
      ))}
    </TabsRoot>
  );
}

/** "Then ask your assistant: ..." under the panels, in both dialogs (14 px, `muted`). */
export function SetupAsk({ locale }: { readonly locale: Locale }): ReactElement {
  return <p className="m-0 text-sm leading-[1.6] text-muted">{t(locale, "connect", "setup.ask")}</p>;
}
