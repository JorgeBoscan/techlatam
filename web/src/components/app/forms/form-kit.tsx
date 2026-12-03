"use client";

import type { ComponentPropsWithoutRef, ReactElement } from "react";

import { cn } from "@/components/ui/cn";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import type { ProfileIssue } from "./profile-document";

/**
 * The form pieces WP13 builds on top of WP05's primitives, kept here
 * (rather than inside the onboarding route) so any later form can import
 * them: the two button styles, the translated-issue list, and the four
 * message callbacks every `TagInput` needs.
 *
 * What this module deliberately does *not* own: `Field`, `Input`,
 * `Select`, `Textarea`, `TagInput`, `Switch`, `SwitchRow` — those are
 * WP05's (`@/components/ui/*`) and are imported directly by callers, not
 * re-exported here. A re-export would make `@/components/ui` look
 * replaceable, and it is not.
 */

type ButtonProps = ComponentPropsWithoutRef<"button">;

/**
 * The primary action's styling, reusing the exact token pairing WP07's
 * landing CTA already ships (`bg-accent` + `text-on-accent`), so onboarding
 * introduces no new colour pairing to contrast-check.
 */
export function PrimaryButton({ className, type = "button", ...props }: Readonly<ButtonProps>): ReactElement {
  return (
    <button
      type={type}
      className={cn(
        "inline-flex min-h-12 items-center justify-center gap-2 rounded-[12px] bg-accent px-5 py-3",
        "text-base font-semibold text-on-accent focus-visible:outline-2 focus-visible:outline-offset-2",
        "focus-visible:outline-accent disabled:opacity-60",
        className,
      )}
      {...props}
    />
  );
}

/** The secondary action (Back, Skip): the surface/border/text pairing WP05's controls use. */
export function SecondaryButton({ className, type = "button", ...props }: Readonly<ButtonProps>): ReactElement {
  return (
    <button
      type={type}
      className={cn(
        "inline-flex min-h-12 items-center justify-center gap-2 rounded-[12px] border border-border bg-surface",
        "px-5 py-3 text-base font-semibold text-text focus-visible:outline-2 focus-visible:outline-offset-2",
        "focus-visible:outline-accent disabled:opacity-60",
        className,
      )}
      {...props}
    />
  );
}

/** The actions row: stacked on a phone, side by side from `sm` up. */
export function FormActions({ children }: Readonly<{ children: React.ReactNode }>): ReactElement {
  return <div className="flex flex-col gap-3 sm:flex-row sm:items-center">{children}</div>;
}

/**
 * One validation failure as a sentence a user can act on: which field,
 * what is wrong, what is acceptable. The issue's `code` picks the
 * translated message — a raw schema message or JSON Pointer can never
 * reach the UI, because the only thing crossing this boundary is that
 * code plus the field name and the bound it broke.
 */
export function issueMessage(locale: Locale, issue: ProfileIssue): string {
  const params: Record<string, string | number> = { field: issue.field };
  if (issue.max !== undefined) params["max"] = issue.max;
  if (issue.min !== undefined) params["min"] = issue.min;
  return t(locale, "onboarding", `errors.${issue.code}`, params);
}

interface IssueListProps {
  locale: Locale;
  title: string;
  issues: readonly ProfileIssue[];
}

/** The refusal, announced: nothing was saved and here is every reason. */
export function IssueList({ locale, title, issues }: Readonly<IssueListProps>): ReactElement | null {
  if (issues.length === 0) return null;
  return (
    <div role="alert" data-testid="profile-issues" className="rounded-[12px] border border-danger bg-surface p-4">
      <p className="text-sm font-semibold text-danger">{title}</p>
      <ul className="mt-2 flex list-disc flex-col gap-1 pl-5 text-sm text-text">
        {issues.map((issue) => (
          <li key={`${issue.code}:${issue.field}`}>{issueMessage(locale, issue)}</li>
        ))}
      </ul>
    </div>
  );
}

export interface TagMessages {
  removeLabel: (value: string) => string;
  duplicateMessage: (value: string) => string;
  capMessage: (max: number) => string;
  lengthMessage: (max: number) => string;
}

/**
 * The four message callbacks `TagInput` requires, translated once and
 * shared by every tag field — rather than four closures per field, which
 * is how two tag inputs end up with different wording.
 */
export function tagMessages(locale: Locale): TagMessages {
  return {
    removeLabel: (value) => t(locale, "onboarding", "tags.remove", { value }),
    duplicateMessage: (value) => t(locale, "onboarding", "tags.duplicate", { value }),
    capMessage: (max) => t(locale, "onboarding", "tags.cap", { max }),
    lengthMessage: (max) => t(locale, "onboarding", "tags.length", { max }),
  };
}

/**
 * The hint under a tag field: the component's own behaviour (Enter or a
 * comma adds a value) plus whatever the field itself needs to say. WP05's
 * `TagInput` treats a comma as the delimiter always, which is exactly
 * what this wording says — if that decision changes, this string changes
 * with it.
 */
export function tagHint(locale: Locale, fieldHint: string): string {
  return `${fieldHint} ${t(locale, "onboarding", "tags.hint")}`;
}
