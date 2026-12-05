"use client";

import type { ReactElement } from "react";

import { t } from "@/i18n/dictionaries";
import { formatDate } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";
import { useTokens } from "@/lib/queries/me";
import type { components } from "@/types/api";

import { RevokeTokenDialog } from "./revoke-dialog";

type PersonalToken = components["schemas"]["PersonalToken"];

const TH = "border-b border-border px-3 py-2 text-left font-bold";

/**
 * One table row per token (ConnectAI.dc.html): the table is the design's at every width, and its wrapper scrolls
 * sideways inside the card rather than widening the page. Name, creation date and last use only: the contract's list
 * item (`PersonalToken`) has no `token` field at all, and nothing here reconstructs one.
 */
function TokenRow({ locale, token }: { readonly locale: Locale; readonly token: PersonalToken }): ReactElement {
  const created = formatDate(locale, new Date(token.created_at), { dateStyle: "medium" });
  const lastUsed =
    token.last_used_at === null || token.last_used_at === undefined
      ? undefined
      : formatDate(locale, new Date(token.last_used_at), { dateStyle: "medium", timeStyle: "short" });

  return (
    <tr data-testid={`token-row-${token.id}`}>
      {/* User-chosen text: wraps rather than overflowing, and `break-words` keeps a long unbroken name inside the card. */}
      <td className="px-3 py-2.5 break-words">{token.name}</td>
      <td className="px-3 py-2.5">{created}</td>
      <td className="px-3 py-2.5">{lastUsed ?? t(locale, "connect", "tokens.never")}</td>
      <td className="px-3 py-2.5 text-right">
        <RevokeTokenDialog locale={locale} token={token} created={created} lastUsed={lastUsed} />
      </td>
    </tr>
  );
}

/** The token list (T090, FR-044), or its loading, error and empty state. */
export function TokenList({ locale }: { readonly locale: Locale }): ReactElement {
  const { data, isLoading, error } = useTokens();

  if (isLoading) {
    return <p className="m-0 pb-3 text-[14px] text-muted">{t(locale, "connect", "tokens.loading")}</p>;
  }
  if (error) {
    return (
      <p role="alert" className="m-0 pb-3 text-[14px] text-danger">
        {t(locale, "connect", "tokens.error")}
      </p>
    );
  }
  const tokens = data?.tokens ?? [];
  if (tokens.length === 0) {
    // An invitation, not an empty table with headers (T090 step 4).
    return (
      <p data-testid="tokens-empty" className="m-0 pb-3 text-[14px] text-muted">
        {t(locale, "connect", "tokens.empty")}
      </p>
    );
  }

  return (
    <div className="overflow-x-auto">
      <table data-testid="token-list" className="w-full border-collapse text-[14px]">
        <thead>
          <tr className="text-muted">
            <th className={TH}>{t(locale, "connect", "tokens.name")}</th>
            <th className={TH}>{t(locale, "connect", "tokens.created")}</th>
            <th className={TH}>{t(locale, "connect", "tokens.lastUsed")}</th>
            <th className={TH}>
              <span className="sr-only">{t(locale, "connect", "tokens.actions")}</span>
            </th>
          </tr>
        </thead>
        <tbody>
          {tokens.map((token) => (
            <TokenRow key={token.id} locale={locale} token={token} />
          ))}
        </tbody>
      </table>
    </div>
  );
}
