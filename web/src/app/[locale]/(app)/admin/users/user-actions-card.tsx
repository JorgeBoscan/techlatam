"use client";

import { type ReactElement, useEffect, useId, useRef } from "react";

import { PAGE_SECONDARY_BUTTON } from "@/components/ui/button-classes";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import type { AdminUserRow } from "@/lib/queries/admin";

import { CARD, H2 } from "../admin-card";
import type { GrantAction } from "./use-grant-flow";
import type { RowAction } from "./users-table";

/** One secondary page button of the card; it hands its own element to the handler, which returns focus to it. */
function ActionButton({
  label,
  className = "",
  onPress,
}: {
  readonly label: string;
  readonly className?: string;
  readonly onPress: (trigger: HTMLElement | null) => void;
}): ReactElement {
  const ref = useRef<HTMLButtonElement>(null);
  return (
    <button
      ref={ref}
      type="button"
      onClick={() => {
        onPress(ref.current);
      }}
      className={`${PAGE_SECONDARY_BUTTON} ${className}`}
    >
      {label}
    </button>
  );
}

/**
 * AdminUsers.dc.html "User actions" card: a `.tl-card` with a 10 px column, the 18 px `h2`, and a wrapping row of
 * secondary page buttons (gap 8). It acts on the user picked in the table, whose email it shows under the title (the
 * render shows none). Ban takes the render's Pause slot and Unban replaces it on a banned account; Reset 30-day CV
 * limit, Pause and Revoke all tokens are not built, so they are not listed. Open profile (reason required) is the
 * render's own button, after Grant and before Reset. Grant AI access (or Revoke AI access once granted) and Reset
 * account (no render shows either) are two more buttons in the same row, the first a secondary page button and the
 * second with the danger treatment. Picking a row moves focus to the
 * heading; the button is where focus returns when its dialog closes.
 */
export function UserActionsCard({
  locale,
  row,
  focusRequested,
  onFocused,
  onAction,
  onReset,
  onGrant,
  onOpenProfile,
}: {
  readonly locale: Locale;
  readonly row: AdminUserRow;
  /** True right after a row was picked (not unpicked): the heading takes focus and scrolls into view. */
  readonly focusRequested: boolean;
  readonly onFocused: () => void;
  readonly onAction: (row: AdminUserRow, action: RowAction, trigger: HTMLElement | null) => void;
  readonly onReset: (row: AdminUserRow, trigger: HTMLElement | null) => void;
  readonly onGrant: (row: AdminUserRow, action: GrantAction, trigger: HTMLElement | null) => void;
  readonly onOpenProfile: (row: AdminUserRow, trigger: HTMLElement | null) => void;
}): ReactElement {
  const titleId = useId();
  const heading = useRef<HTMLHeadingElement>(null);
  // A phone user sees the card (it sits below the table), and a screen reader announces it.
  useEffect(() => {
    if (!focusRequested) return;
    heading.current?.focus();
    heading.current?.scrollIntoView({ block: "nearest" });
    onFocused();
  }, [focusRequested, onFocused]);
  const grantAction: GrantAction = row.ai_grant ? "revoke" : "grant";
  const action: RowAction = row.status === "banned" ? "unban" : "ban";
  return (
    <section aria-labelledby={titleId} className={CARD}>
      <div className="flex flex-col gap-2.5">
        <h2 id={titleId} ref={heading} tabIndex={-1} className={`${H2} outline-none`}>
          {t(locale, "admin", "users.actionsCard")}
        </h2>
        <p className="m-0 text-[14px] leading-[1.6] break-all text-muted">{row.email}</p>
        <div className="flex flex-wrap gap-2">
          <ActionButton
            label={t(locale, "admin", action === "ban" ? "users.ban" : "users.unban")}
            className={action === "ban" ? "border-danger! text-danger!" : ""}
            onPress={(trigger) => {
              onAction(row, action, trigger);
            }}
          />
          <ActionButton
            label={t(locale, "admin", grantAction === "grant" ? "users.grant.action" : "users.grant.revoke")}
            onPress={(trigger) => {
              onGrant(row, grantAction, trigger);
            }}
          />
          <ActionButton
            label={t(locale, "admin", "users.openProfile")}
            onPress={(trigger) => {
              onOpenProfile(row, trigger);
            }}
          />
          <ActionButton
            label={t(locale, "admin", "users.reset")}
            className="border-danger! text-danger!"
            onPress={(trigger) => {
              onReset(row, trigger);
            }}
          />
        </div>
      </div>
    </section>
  );
}
