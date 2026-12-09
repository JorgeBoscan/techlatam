"use client";

import { notFound } from "next/navigation";
import { type ReactElement, useState } from "react";

import { LoadingMoreStatus } from "@/components/app/list/loading-more-status";
import { useEndOfListSentinel } from "@/components/app/list/use-end-of-list-sentinel";
import { PAGE_PRIMARY_BUTTON, PAGE_SECONDARY_BUTTON } from "@/components/ui/button-classes";
import { t, tPlural } from "@/i18n/dictionaries";
import { formatNumber } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";
import { ApiError } from "@/lib/api-client";
import { type AdminUserList, type AdminUserRow, useAdminUsers, type UserTab } from "@/lib/queries/admin";
import { useSession } from "@/lib/queries/me";

import { CARD, H1 } from "../admin-card";
import { AdminFrame } from "../admin-frame";
import { ReasonDialog } from "./reason-dialog";
import { ResetDialog } from "./reset-dialog";
import { type ResetFlow, useResetFlow } from "./use-reset-flow";
import { type Outcome, type UserActions, useUserActions } from "./use-user-actions";
import { UserActionsCard } from "./user-actions-card";
import { SEARCH_INPUT_ID, UserSearch } from "./users-search";
import { UsersTable } from "./users-table";

/** The render's tabs, All first; Banned (new) follows Paused. */
const TABS: readonly UserTab[] = ["all", "active", "waitlist", "paused", "banned"];

/** AdminUsers.dc.html: the tabs are buttons, the current one the filled accent button, the others the surface one. */
function Tabs({
  locale,
  current,
  waitlistCount,
  onPick,
}: {
  readonly locale: Locale;
  readonly current: UserTab;
  readonly waitlistCount: number | undefined;
  readonly onPick: (tab: UserTab) => void;
}): ReactElement {
  return (
    <div role="group" aria-label={t(locale, "admin", "users.tabsLabel")} className="flex flex-wrap gap-2">
      {TABS.map((tab) => {
        const label = t(locale, "admin", `users.tabs.${tab}`);
        const withCount = tab === "waitlist" && waitlistCount !== undefined;
        return (
          <button
            key={tab}
            type="button"
            aria-pressed={tab === current}
            onClick={() => {
              onPick(tab);
            }}
            className={tab === current ? PAGE_PRIMARY_BUTTON : PAGE_SECONDARY_BUTTON}
          >
            {withCount
              ? t(locale, "admin", "users.tabWithCount", { label, count: formatNumber(locale, waitlistCount) })
              : label}
          </button>
        );
      })}
    </div>
  );
}

function resultMessage(locale: Locale, outcome: Outcome): string {
  const key = {
    ban: "users.result.banned",
    unban: "users.result.unbanned",
    reset: "users.result.reset",
  }[outcome.action] as "users.result.banned";
  const said = t(locale, "admin", key, { email: outcome.email });
  return outcome.signedOut ? said : `${said} ${t(locale, "admin", "users.result.signOutFailed")}`;
}

/** A refusal the dialog can show: the server's `error.code`, in the page's language. */
function failureMessage(locale: Locale, code: string | undefined): string | undefined {
  if (code === undefined) return undefined;
  if (code === "cannot_ban_admin") return t(locale, "admin", "users.dialog.errors.cannotBanAdmin");
  if (code === "conflict") return t(locale, "admin", "users.dialog.errors.conflict");
  return t(locale, "admin", "users.dialog.errors.generic");
}

function Body({
  locale,
  rows,
  loading,
  failed,
  retry,
  busy,
  selectedId,
  onSelect,
  onLastRowFocus,
}: {
  readonly locale: Locale;
  readonly rows: readonly AdminUserRow[] | undefined;
  readonly loading: boolean;
  readonly failed: boolean;
  readonly retry: () => void;
  readonly busy: boolean;
  readonly selectedId: string | undefined;
  readonly onSelect: (row: AdminUserRow) => void;
  readonly onLastRowFocus: () => void;
}): ReactElement {
  if (rows === undefined && failed) {
    return (
      <div role="alert" className={`${CARD} flex flex-col items-start gap-3`}>
        <h2 className="m-0 font-display text-[18px] leading-[1.2] font-bold text-text">
          {t(locale, "admin", "users.error.heading")}
        </h2>
        <p className="m-0 text-[14px] leading-[1.6] text-muted">{t(locale, "admin", "users.error.body")}</p>
        <button type="button" onClick={retry} className={PAGE_SECONDARY_BUTTON}>
          {t(locale, "admin", "users.error.retry")}
        </button>
      </div>
    );
  }
  if (rows === undefined || loading) {
    return (
      <p role="status" className="m-0 text-[14px] text-muted">
        {t(locale, "admin", "users.loading")}
      </p>
    );
  }
  if (rows.length === 0) {
    return (
      <div className={CARD}>
        <p role="status" className="m-0 text-[14px] text-muted">
          {t(locale, "admin", "users.empty")}
        </p>
      </div>
    );
  }
  return (
    <UsersTable
      locale={locale}
      rows={rows}
      busy={busy}
      selectedId={selectedId}
      onSelect={onSelect}
      onLastRowFocus={onLastRowFocus}
    />
  );
}

/** The counts of the first page: every page carries them, whatever the email search. */
function firstCounts(
  data: { readonly pages: readonly AdminUserList[] } | undefined,
): AdminUserList["counts"] | undefined {
  return data?.pages[0]?.counts;
}

/** The next page, once: a no-op at the end of the list or while one is already on its way. */
function loadNextPage(
  users: Pick<ReturnType<typeof useAdminUsers>, "hasNextPage" | "isFetchingNextPage" | "fetchNextPage">,
): void {
  if (users.hasNextPage && !users.isFetchingNextPage) void users.fetchNextPage();
}

/**
 * Under the table: the sentinel that loads the next page on scroll (the hook Today uses), the "Loading more users…"
 * line while it does, and a polite line that says how many users are shown once a page lands.
 */
function ListFooter({
  locale,
  rows,
  users,
  sentinelRef,
}: {
  readonly locale: Locale;
  readonly rows: readonly AdminUserRow[] | undefined;
  readonly users: Pick<ReturnType<typeof useAdminUsers>, "isFetchingNextPage">;
  readonly sentinelRef: React.RefObject<HTMLDivElement | null>;
}): ReactElement {
  return (
    <>
      <div ref={sentinelRef} aria-hidden="true" className="h-px" />
      {users.isFetchingNextPage && <LoadingMoreStatus label={t(locale, "admin", "users.loadingMore")} />}
      <p aria-live="polite" className="sr-only">
        {rows?.length ? tPlural(locale, "admin", "users.shown", rows.length) : ""}
      </p>
    </>
  );
}

/** The card for the picked user; none until one is picked, and none once that user is no longer in the list (another tab). */
function SelectedCard({
  locale,
  rows,
  selectedId,
  focusRequested,
  onFocused,
  onAction,
  onReset,
}: {
  readonly locale: Locale;
  readonly rows: readonly AdminUserRow[] | undefined;
  readonly selectedId: string | undefined;
  readonly focusRequested: boolean;
  readonly onFocused: () => void;
  readonly onAction: UserActions["open"];
  readonly onReset: ResetFlow["open"];
}): ReactElement | null {
  const row = rows?.find((candidate) => candidate.id === selectedId);
  if (!row) return null;
  return (
    <UserActionsCard
      locale={locale}
      row={row}
      focusRequested={focusRequested}
      onFocused={onFocused}
      onAction={onAction}
      onReset={onReset}
    />
  );
}

/** Where focus goes when a dialog closes: the card button that opened it, or the search field when that row is gone. */
function returnFocusTo(trigger: HTMLElement | null): HTMLElement | null {
  return trigger?.isConnected ? trigger : document.getElementById(SEARCH_INPUT_ID);
}

function ResetAccountDialog({
  locale,
  flow,
}: {
  readonly locale: Locale;
  readonly flow: ResetFlow;
}): ReactElement | null {
  const { target } = flow;
  if (!target) return null;
  return (
    <ResetDialog
      locale={locale}
      open
      email={target.row.email}
      pending={flow.pending}
      error={failureMessage(locale, flow.failure)}
      onSubmit={flow.confirm}
      onOpenChange={(open) => {
        if (!open) flow.close();
      }}
      returnTo={() => returnFocusTo(target.trigger)}
    />
  );
}

function ActionDialog({
  locale,
  actions,
}: {
  readonly locale: Locale;
  readonly actions: UserActions;
}): ReactElement | null {
  const { target } = actions;
  if (!target) return null;
  return (
    <ReasonDialog
      locale={locale}
      open
      email={target.row.email}
      action={target.action}
      pending={actions.pending}
      error={failureMessage(locale, actions.failure)}
      onSubmit={actions.confirm}
      onOpenChange={(open) => {
        if (!open) actions.close();
      }}
      // Where focus goes on close: the row's Actions button, or the search field when that row is gone.
      returnTo={() => returnFocusTo(target.trigger)}
    />
  );
}

/**
 * Users and waitlist (F11, `docs/design/pages/AdminUsers.dc.html`): search by email with suggestions, the status tabs,
 * the table and, per row, an Actions button that picks the user for the "User actions" card (Ban, Unban or Reset account) and its dialogs. The page is a convenience, never the
 * guard: the server answers a user session and every personal token with 403, and a 403 here shows the not-found page.
 * Not built here: User cap, Let in, Reset CV limit, Open profile, Pause, Revoke all tokens.
 */
export function AdminUsers({ locale }: { readonly locale: Locale }): ReactElement | null {
  const session = useSession();
  const isAdmin = session.data?.role === "admin";
  const [tab, setTab] = useState<UserTab>("all");
  const [email, setEmail] = useState("");
  const users = useAdminUsers(tab, email, isAdmin);
  const actions = useUserActions();
  const reset = useResetFlow(locale, actions.announce);
  const rows = users.data?.pages.flatMap((page) => page.items);
  const sentinelRef = useEndOfListSentinel(users);
  const [selectedId, setSelectedId] = useState<string | undefined>(undefined);
  const [focusCard, setFocusCard] = useState(false);

  if (session.isPending) return null;
  if (session.data && !isAdmin) notFound();
  if (users.error instanceof ApiError && users.error.status === 403) notFound();

  return (
    <AdminFrame locale={locale} current="users">
      <h1 className={H1}>{t(locale, "admin", "users.title")}</h1>
      <div className="flex flex-wrap items-center gap-3">
        <UserSearch locale={locale} onApply={setEmail} />
        <Tabs locale={locale} current={tab} waitlistCount={firstCounts(users.data)?.waitlist} onPick={setTab} />
      </div>
      <p role="status" className="m-0 text-[14px] leading-[1.6] text-text empty:hidden">
        {actions.outcome ? resultMessage(locale, actions.outcome) : ""}
      </p>
      <Body
        locale={locale}
        rows={rows}
        loading={users.isPending}
        failed={users.isError}
        retry={() => void users.refetch()}
        busy={users.isFetching}
        onLastRowFocus={() => {
          loadNextPage(users);
        }}
        selectedId={selectedId}
        onSelect={(row) => {
          setFocusCard(row.id !== selectedId);
          setSelectedId(row.id === selectedId ? undefined : row.id);
        }}
      />
      <ListFooter locale={locale} rows={rows} users={users} sentinelRef={sentinelRef} />
      <SelectedCard
        locale={locale}
        rows={rows}
        selectedId={selectedId}
        focusRequested={focusCard}
        onFocused={() => {
          setFocusCard(false);
        }}
        onAction={actions.open}
        onReset={reset.open}
      />
      <ActionDialog locale={locale} actions={actions} />
      <ResetAccountDialog locale={locale} flow={reset} />
    </AdminFrame>
  );
}
