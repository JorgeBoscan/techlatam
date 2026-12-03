"use client";

import type { ReactElement } from "react";

import { t } from "@/i18n/dictionaries";
import { formatDate } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";
import { useTokens } from "@/lib/queries/me";
import type { components } from "@/types/api";

import { RevokeTokenDialog } from "./revoke-dialog";

type PersonalToken = components["schemas"]["PersonalToken"];

/**
 * Stacked cards rather than a table at every width (area rules require
 * cards on phones; one layout means there is no second copy of the row
 * markup to diverge, and no horizontal scroll to avoid at 360 px). Each
 * field keeps its visible label, so a card reads on its own.
 */
function TokenCard({ locale, token }: { readonly locale: Locale; readonly token: PersonalToken }): ReactElement {
  const created = formatDate(locale, new Date(token.created_at), { dateStyle: "medium" });
  const lastUsed =
    token.last_used_at === null || token.last_used_at === undefined
      ? t(locale, "connect", "tokens.never")
      : formatDate(locale, new Date(token.last_used_at), { dateStyle: "medium", timeStyle: "short" });

  return (
    <li
      data-testid={`token-row-${token.id}`}
      className="flex flex-col gap-3 rounded-[14px] border border-border bg-surface p-4 sm:flex-row sm:items-center sm:gap-6"
    >
      <div className="min-w-0 sm:flex-1">
        <p className="text-xs text-muted">{t(locale, "connect", "tokens.name")}</p>
        {/* User-chosen text: truncated visually, never overflowing, and
            still complete to assistive technology and on hover. */}
        <p className="truncate font-medium text-text" title={token.name}>
          {token.name}
        </p>
      </div>
      <div className="sm:w-40">
        <p className="text-xs text-muted">{t(locale, "connect", "tokens.created")}</p>
        <p className="text-sm text-text">{created}</p>
      </div>
      <div className="sm:w-48">
        <p className="text-xs text-muted">{t(locale, "connect", "tokens.lastUsed")}</p>
        <p className="text-sm text-text">{lastUsed}</p>
      </div>
      <RevokeTokenDialog locale={locale} token={token} created={created} lastUsed={lastUsed} />
    </li>
  );
}

/**
 * The token list (T090, FR-044). Renders **name, creation date and last
 * use only** — the contract's list item (`PersonalToken`) has no `token`
 * field at all, and nothing here reconstructs one.
 */
export function TokenList({ locale }: { readonly locale: Locale }): ReactElement {
  const { data, isLoading, error } = useTokens();

  if (isLoading) {
    return <p className="text-sm text-muted">{t(locale, "connect", "tokens.loading")}</p>;
  }
  if (error) {
    return (
      <p role="alert" className="text-sm text-danger">
        {t(locale, "connect", "tokens.error")}
      </p>
    );
  }
  const tokens = data?.tokens ?? [];
  if (tokens.length === 0) {
    // An invitation, not an empty table with headers (T090 step 4).
    return (
      <p data-testid="tokens-empty" className="text-sm text-muted">
        {t(locale, "connect", "tokens.empty")}
      </p>
    );
  }

  return (
    <ul data-testid="token-list" className="flex flex-col gap-3">
      {tokens.map((token) => (
        <TokenCard key={token.id} locale={locale} token={token} />
      ))}
    </ul>
  );
}
