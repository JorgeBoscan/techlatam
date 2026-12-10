"use client";

import Link from "next/link";
import type { ComponentPropsWithoutRef, ReactElement, ReactNode, RefObject } from "react";
import { useEffect, useRef, useState } from "react";

import { cn } from "@/components/ui/cn";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { ApiError } from "@/lib/api-client";

import { type ProfileIssue, serverIssues } from "./profile-document";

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

const BUTTON_BASE = cn(
  "inline-flex min-h-12 items-center justify-center gap-2 whitespace-nowrap rounded-[12px] border px-5 py-[13px]",
  "text-[15px] font-semibold focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent-text",
);
const PRIMARY_CLASSES = cn(BUTTON_BASE, "border-accent bg-accent text-on-accent disabled:opacity-60");
const SECONDARY_CLASSES = cn(BUTTON_BASE, "border-border bg-surface text-text disabled:opacity-60");

/**
 * The primary action: 48 px, radius 12, 15 / 600, `accent` fill (`Onboarding.dc.html` "Continue"). The colour
 * pairing is the one the landing CTA already ships, so onboarding adds no pairing to contrast-check.
 */
export function PrimaryButton({ className, type = "button", ...props }: Readonly<ButtonProps>): ReactElement {
  return <button type={type} className={cn(PRIMARY_CLASSES, className)} {...props} />;
}

/** The secondary action (Back, Skip): `surface` fill, `line` border, `ink` text. */
export function SecondaryButton({ className, type = "button", ...props }: Readonly<ButtonProps>): ReactElement {
  return <button type={type} className={cn(SECONDARY_CLASSES, className)} {...props} />;
}

/** A link drawn as one of the two buttons: the design's "Skip for now", "Back" and "Go to Today" are anchors. */
export function ButtonLink({
  href,
  tone,
  className,
  ...props
}: Readonly<
  { href: string; tone: "primary" | "secondary" } & Omit<ComponentPropsWithoutRef<typeof Link>, "href">
>): ReactElement {
  return (
    <Link href={href} className={cn(tone === "primary" ? PRIMARY_CLASSES : SECONDARY_CLASSES, className)} {...props} />
  );
}

/**
 * The actions row each step ends with: Back (or nothing) at the left, the forward actions at the right, wrapping
 * when the width runs out (`display: flex; flex-wrap: wrap; justify-content: space-between; gap: 12px`).
 */
export function StepActions({ back, children }: Readonly<{ back?: ReactNode; children: ReactNode }>): ReactElement {
  return (
    <div className="flex flex-wrap items-center justify-between gap-3">
      <div>{back}</div>
      <div className="flex flex-wrap gap-3">{children}</div>
    </div>
  );
}

/** The page title of the design's form pages: Space Grotesk 700, 34 px (30 on a phone), line height 1.1. */
export const PAGE_TITLE_CLASSES = cn(
  "m-0 font-display text-[30px] font-bold leading-[1.1] tracking-[-0.02em] text-text min-[641px]:text-[34px]",
);

/** A failed save, announced as an alert (WCAG 4.1.3) so a screen reader hears it without moving focus. */
export function SubmitError({ children }: Readonly<{ children: ReactNode }>): ReactElement {
  return (
    <p role="alert" className="m-0 text-sm text-danger">
      {children}
    </p>
  );
}

/** The title and the muted lead every onboarding step opens with. */
export function StepIntro({ title, lead }: Readonly<{ title: string; lead: string }>): ReactElement {
  return (
    <>
      <h1 className={PAGE_TITLE_CLASSES}>{title}</h1>
      <p className="m-0 text-[15px] leading-[1.6] text-muted">{lead}</p>
    </>
  );
}

/** A card of the design's form pages: radius 18, `line` border, `surface` fill, padding 24 (16 on a phone). */
export function FormCard({ className, ...props }: Readonly<ComponentPropsWithoutRef<"section">>): ReactElement {
  return (
    <section
      className={cn("box-border rounded-[18px] border border-border bg-surface p-4 min-[641px]:p-6", className)}
      {...props}
    />
  );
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

/** A form card's heading (Onboarding.dc.html "Your profile"): display font, 20 px, bold. */
export const CARD_HEADING = "m-0 font-display text-xl font-bold leading-[1.2] tracking-[-0.01em] text-text";

/**
 * Moves focus to the first control a refused Continue marked invalid, in page order. An invalid group (a fieldset, the
 * way the discard dialog marks its reasons) hands focus to its own first control.
 */
function focusFirstInvalid(root: HTMLElement | null): void {
  const first = root?.querySelector<HTMLElement>("[aria-invalid=true]");
  const target = first instanceof HTMLFieldSetElement ? first.querySelector<HTMLElement>("input, button") : first;
  target?.focus();
}

/** A form's ref and `refuse()`: call it when Continue is refused and focus lands on the first invalid control. */
export function useFocusOnRefusal(): { formRef: RefObject<HTMLFormElement | null>; refuse: () => void } {
  const formRef = useRef<HTMLFormElement>(null);
  const [refusals, setRefusals] = useState(0);
  useEffect(() => {
    if (refusals > 0) focusFirstInvalid(formRef.current);
  }, [refusals]);
  return {
    formRef,
    refuse: () => {
      setRefusals((count) => count + 1);
    },
  };
}

/** A numbered step's heading inside a card (TokenShown.dc.html "Set up your assistant"): display font, 18 px, bold. */
export const STEP_HEADING = "m-0 font-display text-lg leading-[1.2] font-bold tracking-[-0.01em] text-text";

/**
 * A failed profile save as issues, when the server named the refused fields (422 `invalid_profile`); `undefined` for
 * any other failure, which keeps the page's own "try again". Shared by onboarding step 1 and the Profile page.
 */
export function refusedFields(error: unknown): ProfileIssue[] | undefined {
  return error instanceof ApiError && error.code === "invalid_profile" ? serverIssues(error.body) : undefined;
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

/** The placeholder every tag field of onboarding and Profile shares. */
export function tagPlaceholder(locale: Locale): string {
  return t(locale, "onboarding", "profile.tagPlaceholder");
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
