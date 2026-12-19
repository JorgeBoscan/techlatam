import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { ApiError } from "@/lib/api-client";
import {
  type AdminCompany,
  checkConflictOf,
  type CompanyAction,
  failureCodeOf,
  isChecking,
} from "@/lib/queries/admin-companies";

import { JOB_SOURCES } from "../../../(public)/sources/sources-data";
import { timeLeft } from "./time-left";

/** AdminCompanies.dc.html's filters, in the render's order. */
export const FILTERS = ["all", "active", "discovered", "failing", "disabled"] as const;
export type Filter = (typeof FILTERS)[number];

export function filterRows(rows: readonly AdminCompany[], filter: Filter): readonly AdminCompany[] {
  return filter === "all" ? rows : rows.filter((c) => c.status === filter);
}

/** The key of a row: a company is its ATS and its board id. */
export function rowKey(c: Pick<AdminCompany, "source" | "board">): string {
  return `${c.source}/${c.board}`;
}

/**
 * An ATS whose company ids are hosts (Teamtailor, Workday): no admin action may add a host to the fetch allowlist (AGENTS.md,
 * exception 7), so these rows can only be switched off here and the Add dialog does not offer them.
 */
export const HOST_SITES: ReadonlySet<string> = new Set(["teamtailor", "workday"]);

/** The Add dialog's ATS: every ATS of the Sources list except the host sites. */
export const ADD_SOURCES: readonly { readonly key: string; readonly name: string }[] = JOB_SOURCES.filter(
  (s) => s.kind === "ats" && !HOST_SITES.has(s.key),
).map(({ key, name }) => ({ key, name }));

export const MAX_NAME_CHARS = 200;

const BOARD_ID = /^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$/;
const GEM_ID = /^[A-Za-z0-9][A-Za-z0-9_-]{0,99}$/;

/** The board-id rule of an ATS: the one the server holds (internal/settings/overlay.go); the server decides. */
export function boardPattern(source: string): RegExp {
  return source === "gem" ? GEM_ID : BOARD_ID;
}

/** What a row's last cell shows: nothing, or one button (blocked, with the reason, while it cannot be used). */
export type RowAction =
  | { readonly kind: "none" }
  | { readonly kind: "button"; readonly action: CompanyAction; readonly blocked: string | undefined };

function checkBlock(locale: Locale, c: AdminCompany, now: string): string | undefined {
  if (isChecking(c)) return t(locale, "admin", "companies.action.checking");
  const wait = timeLeft(locale, c.next_check_at, now);
  return wait ? t(locale, "admin", "companies.action.availableIn", { time: wait }) : undefined;
}

/** One action per status, as drawn: Active, Disable; Discovered and Disabled, Activate; Failing, Check. Host sites: Disable only. */
export function rowActionOf(locale: Locale, c: AdminCompany, now: string): RowAction {
  const hostSite = HOST_SITES.has(c.source);
  if (c.status === "disabled") {
    return hostSite ? { kind: "none" } : { kind: "button", action: "activate", blocked: undefined };
  }
  if (hostSite || c.status === "active") return { kind: "button", action: "disable", blocked: undefined };
  if (c.status === "discovered") return { kind: "button", action: "activate", blocked: undefined };
  return { kind: "button", action: "check", blocked: checkBlock(locale, c, now) };
}

/** The server words a multi-match the same for both actions; the page names the action the admin tried. */
function multiMatchKey(
  action: CompanyAction,
): "companies.error.multiMatchActivate" | "companies.error.multiMatchDisable" {
  return action === "activate" ? "companies.error.multiMatchActivate" : "companies.error.multiMatchDisable";
}

/** A refusal the admin cannot fix from the page: the row's button goes, so there is nothing to retry. */
export function isFinalRefusal(error: unknown): boolean {
  return failureCodeOf(error) === "multi_match";
}

function conflictMessage(locale: Locale, error: unknown, name: string, now: string): string | undefined {
  const conflict = checkConflictOf(error);
  if (!conflict) return undefined;
  if (conflict.reason === "running") return t(locale, "admin", "companies.error.running", { company: name });
  if (conflict.reason === "disabled") return t(locale, "admin", "companies.error.disabled", { company: name });
  const wait = timeLeft(locale, conflict.next_check_at, now);
  return wait
    ? t(locale, "admin", "companies.error.cooldown", { time: wait })
    : t(locale, "admin", "companies.error.cooldownLater");
}

/** The inline sentence for a refused or failed row action; anything unknown (a 503 while paused too) is "could not be made". */
export function companyErrorMessage(
  locale: Locale,
  error: unknown,
  row: { readonly name: string; readonly action: CompanyAction },
  now: string,
): string {
  const code = failureCodeOf(error);
  if (code === "host_site") return t(locale, "admin", "companies.error.hostSite");
  if (code === "multi_match") return t(locale, "admin", multiMatchKey(row.action));
  if (error instanceof ApiError && error.status === 404) return t(locale, "admin", "companies.error.notFound");
  return conflictMessage(locale, error, row.name, now) ?? t(locale, "admin", "companies.error.unavailable");
}
