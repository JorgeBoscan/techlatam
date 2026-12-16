"use client";

import type { ReactElement } from "react";

import { PAGE_PRIMARY_BUTTON, PAGE_SECONDARY_BUTTON } from "@/components/ui/button-classes";
import { t } from "@/i18n/dictionaries";
import { formatDate, formatNumber } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";
import type { AdminUserRow } from "@/lib/queries/admin";

import { CARD } from "../admin-card";

/** AdminUsers.dc.html `th` / `td`: padding 8 / 10 by 12, 1 px `line` rule under each row, 14 px text. */
const TH = "border-b border-border px-3 py-2";
const TD = "border-b border-border px-3 py-2.5 text-[14px]";
const CHIP = "inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 text-[12px]";

/** The render's chips: Active and Paused are the neutral `chip`, Waitlist the accent one; Banned (not drawn) takes the danger tokens. */
const STATUS_CHIP: Record<AdminUserRow["status"], string> = {
  active: "bg-chip font-medium text-muted",
  paused: "bg-chip font-medium text-muted",
  waitlist: "bg-accent-soft font-semibold text-accent-text",
  banned: "bg-danger-soft font-semibold text-danger",
};

export type RowAction = "ban" | "unban";

function date(locale: Locale, iso: string | null | undefined): string {
  if (!iso) return t(locale, "admin", "users.none");
  return formatDate(locale, new Date(iso), { dateStyle: "medium", timeZone: "UTC" });
}

function UserRow({
  locale,
  row,
  selected,
  onSelect,
  onLetIn,
  onFocus,
}: {
  readonly locale: Locale;
  readonly row: AdminUserRow;
  readonly selected: boolean;
  readonly onSelect: (row: AdminUserRow) => void;
  readonly onLetIn: (row: AdminUserRow, action: "letIn", trigger: HTMLElement | null) => void;
  readonly onFocus: (() => void) | undefined;
}): ReactElement {
  const waiting = row.status === "waitlist";
  return (
    <tr>
      <td className={`${TD} whitespace-nowrap`}>{row.email}</td>
      <td className={TD}>
        <div className="flex flex-wrap items-center gap-1.5">
          <span className={`${CHIP} ${STATUS_CHIP[row.status]}`}>
            {t(locale, "admin", `users.status.${row.status}`)}
          </span>
          {row.ai_grant && (
            <span className={`${CHIP} bg-accent-soft font-semibold whitespace-nowrap text-accent-text`}>
              {t(locale, "admin", "users.grant.marker")}
            </span>
          )}
        </div>
      </td>
      <td className={`${TD} whitespace-nowrap`}>{date(locale, row.signed_up_at)}</td>
      <td className={`${TD} whitespace-nowrap`}>{date(locale, row.last_active_at)}</td>
      <td className={`${TD} whitespace-nowrap`}>
        {waiting
          ? t(locale, "admin", "users.none")
          : t(locale, "admin", "users.savedApplied", {
              saved: formatNumber(locale, row.saved_count),
              applied: formatNumber(locale, row.applied_count),
            })}
      </td>
      <td className={TD}>
        {waiting ? (
          // The render draws one accent button here, in place of Actions.
          <button
            type="button"
            onFocus={onFocus}
            aria-label={t(locale, "admin", "users.letIn.label", { email: row.email })}
            onClick={(event) => {
              onLetIn(row, "letIn", event.currentTarget);
            }}
            className={PAGE_PRIMARY_BUTTON}
          >
            {t(locale, "admin", "users.letIn.button")}
          </button>
        ) : (
          <button
            type="button"
            aria-pressed={selected}
            onFocus={onFocus}
            aria-label={t(locale, "admin", "users.actionsFor", { email: row.email })}
            onClick={() => {
              onSelect(row);
            }}
            className={selected ? PAGE_PRIMARY_BUTTON : PAGE_SECONDARY_BUTTON}
          >
            {t(locale, "admin", "users.actions")}
          </button>
        )}
      </td>
    </tr>
  );
}

/**
 * The users table (AdminUsers.dc.html): a `.tl-card` holding a scrolling table, as the design draws it at every width
 * (it has no card layout for a phone). A row's Actions button picks that user for the "User actions" card below. A waitlisted account has no activity to show, so Saved / applied reads "—".
 */
export function UsersTable({
  locale,
  rows,
  busy,
  selectedId,
  onSelect,
  onLetIn,
  onLastRowFocus,
}: {
  readonly locale: Locale;
  readonly rows: readonly AdminUserRow[];
  readonly busy: boolean;
  readonly selectedId: string | undefined;
  readonly onSelect: (row: AdminUserRow) => void;
  /** Let in on a waitlisted row: opens the confirm dialog. */
  readonly onLetIn: (row: AdminUserRow, action: "letIn", trigger: HTMLElement | null) => void;
  /** Focus reached the last row's Actions button: the next page loads, so a keyboard user is never stopped at the end. */
  readonly onLastRowFocus: () => void;
}): ReactElement {
  return (
    <div className={CARD} aria-busy={busy}>
      <div className="overflow-x-auto">
        <table className="w-full border-collapse" aria-label={t(locale, "admin", "users.tableLabel")}>
          <thead>
            <tr className="text-left text-[13px] text-muted">
              {(["email", "status", "signedUp", "lastActive", "savedApplied", "actions"] as const).map((column) => (
                <th key={column} scope="col" className={`${TH} whitespace-nowrap`}>
                  {t(locale, "admin", `users.columns.${column}`)}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {rows.map((row, index) => (
              <UserRow
                key={row.id}
                locale={locale}
                row={row}
                selected={row.id === selectedId}
                onSelect={onSelect}
                onLetIn={onLetIn}
                onFocus={index === rows.length - 1 ? onLastRowFocus : undefined}
              />
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}
