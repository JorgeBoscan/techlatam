"use client";

import { useRouter } from "next/navigation";
import type { ReactElement } from "react";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { useSession } from "@/lib/queries/me";

import { stepPath } from "./onboarding-steps";

/**
 * Today's explanation for an incomplete account (T068, F9: "step one can
 * be skipped, and Today then explains what's missing and how to finish
 * it"). This is **onboarding's component, placed on Today**: at the time
 * of writing, WP14's Today page and its named slot for this component
 * (`WP14-today-list.md`, T070) do not exist in this lane — WP14 is a
 * separate, unmerged lane — so this file exists standalone and self-
 * contained, ready to be dropped into that slot once it lands. See this
 * WP's handover note for the exact integration step still pending.
 *
 * Reads the session itself (`useSession`) rather than taking the
 * `onboarding` flags as a prop, specifically so the state is the
 * server's, never a local "skipped" flag — a user who skips step 1 on
 * a phone and opens Today on a laptop sees the same message (T068's own
 * validation item), because both sessions ask the same account.
 *
 * Permanent until resolved, not dismissible (T068's recorded choice):
 * this is missing information about the account's own ranking quality,
 * not a one-off notification, so dismissing it would let a user forget
 * it is still true. Renders nothing once a profile exists, in either
 * case below.
 */
export function MissingProfileNotice({ locale }: Readonly<{ locale: Locale }>): ReactElement | null {
  const router = useRouter();
  const session = useSession();
  const state = session.data?.onboarding;

  if (state === undefined || state.has_profile) {
    return null;
  }

  const both = !state.has_preferences;
  const href = stepPath(locale, "profile");

  return (
    <div
      data-testid="missing-profile-notice"
      className="flex flex-col gap-2 rounded-[18px] border border-border bg-surface p-4"
    >
      <p className="font-semibold text-text">
        {t(locale, "onboarding", both ? "missingProfile.titleBoth" : "missingProfile.titleProfile")}
      </p>
      <p className="text-sm text-muted">
        {t(locale, "onboarding", both ? "missingProfile.bodyBoth" : "missingProfile.bodyProfile")}
      </p>
      {/*
        Review cycle 2, non-blocking item 1: kept as a real `<a href>`
        (role "link", a working `href` for keyboard/right-click/open-in-
        new-tab) but with the click intercepted into a `router.push` —
        a plain navigation here is a full page reload, which
        `onboarding.spec.ts`'s header comment already confirmed by hand
        for this exact link: it re-evaluates `api-mock/store.ts`'s
        module-level `world` from scratch, throwing away the dev-only
        role switch's blank-account state the e2e suite needs to reach
        this notice at all.

        Review cycle 4, finding 3: the interception only takes over the
        plain left click a client-side route change replaces. A
        modifier click (cmd/ctrl/shift/alt) or a non-primary button is
        the browser's own "open in a new tab/window" request, which
        `preventDefault` would otherwise swallow, trapping the user on
        this page and away from Today — so those are left alone to fall
        through to the real `href`.
      */}
      <a
        href={href}
        className="text-sm font-medium text-accent-text underline"
        onClick={(event) => {
          if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button !== 0) {
            return;
          }
          event.preventDefault();
          router.push(href);
        }}
      >
        {t(locale, "onboarding", both ? "missingProfile.linkBoth" : "missingProfile.link")}
      </a>
    </div>
  );
}
