"use client";

import { type ReactElement, type ReactNode, useEffect, useRef } from "react";

import { FormCard } from "@/components/app/forms/form-kit";
import { PAGE_PRIMARY_BUTTON, PAGE_SECONDARY_BUTTON } from "@/components/ui/button-classes";
import { t } from "@/i18n/dictionaries";
import { formatDate } from "@/i18n/format";
import { type Locale, localePath } from "@/i18n/locales";
import type { AIRunState } from "@/lib/queries/ai-run";

import { FOCUS_MARGIN, focusClear } from "./ai-run-focus";
import { dateTime, dayOf, longDate } from "./ai-run-format";
import type { HoldStage } from "./ai-run-hold";
import { AiRunProgress } from "./ai-run-progress";
import { inCooldown, type ProgressSteps, type StateCard } from "./ai-run-state";

/** What a card's button does; the page decides, the card only draws. */
export interface CardActions {
  readonly onRunCurrent: () => void;
  readonly onTryAgainCv: () => void;
  readonly onRetryRun: () => void;
  readonly onReloadState: () => void;
  /** The run button's rules: no consent, or a request in flight, and the click does nothing. */
  readonly runBlocked: boolean;
}

const LABEL = "text-xs font-bold tracking-[.08em] text-accent-text uppercase";

interface ActionLink {
  readonly kind: "link";
  readonly href: string;
  readonly primary: boolean;
}
interface ActionButton {
  readonly kind: "button";
  readonly onClick: () => void;
  readonly primary: boolean;
  readonly blocked?: boolean;
}
type Action = ActionLink | ActionButton;

type Key = Parameters<typeof t<"ai-run">>[2];

/** One line per condition the account does not meet yet, with its progress (FR-007). */
function missingLines(locale: Locale, state: AIRunState): string[] {
  return state.eligibility.missing.map(({ condition, have, need }) => {
    if (condition === "account_age") {
      return t(locale, "ai-run", "states.notYet.accountAge", { have, need, days: Math.max(need - have, 0) });
    }
    if (condition === "active_days") return t(locale, "ai-run", "states.notYet.activeDays", { have, need });
    return t(locale, "ai-run", "states.notYet.onboarding");
  });
}

/** The time the daily cap resets, in the viewer's language and time zone (the server names the instant). */
function resetTime(locale: Locale, instant: string | undefined): string {
  return instant ? formatDate(locale, new Date(instant), { timeStyle: "short" }) : "";
}

/** The "used" card's sentence: the date the month resets, and when the ranking in hand was made, if there is one. */
function usedBody(locale: Locale, state: AIRunState): string {
  const latest = state.latest_ranking;
  const date = longDate(locale, state.resets_on);
  return latest
    ? t(locale, "ai-run", "states.used.body", { date, rankedOn: dayOf(locale, latest.created_at) })
    : t(locale, "ai-run", "states.used.bodyNoRanking", { date });
}

/** The title and the sentence under it; four of them carry a date the server named. */
function textFor(locale: Locale, card: StateCard, state: AIRunState, now: Date): { title: string; body: string } {
  const text = (name: "title" | "body"): string => t(locale, "ai-run", `states.${card}.${name}` as Key);
  if (card === "used") return { title: text("title"), body: usedBody(locale, state) };
  if (card === "cooldown") {
    const date = longDate(locale, state.cv.next_upload_on ?? "");
    return { title: t(locale, "ai-run", "states.cooldown.title", { date }), body: text("body") };
  }
  if (card === "tryTomorrow") {
    const time = resetTime(locale, state.new_account_cap.resets_at);
    return {
      title: t(locale, "ai-run", "states.tryTomorrow.title", { time }),
      body: t(locale, "ai-run", "states.tryTomorrow.body", { time }),
    };
  }
  if (card === "correction") {
    const until = dateTime(locale, state.cv.correction_until ?? "");
    return { title: text("title"), body: t(locale, "ai-run", "states.correction.body", { until }) };
  }
  if (card === "noMatches" && inCooldown(state, now)) {
    // The upload is hidden while the CV part can't be replaced: say when it opens, not "upload below" (v1-63).
    const date = longDate(locale, state.cv.next_upload_on ?? "");
    return { title: text("title"), body: t(locale, "ai-run", "states.noMatches.bodyCooldown", { date }) };
  }
  return { title: text("title"), body: text("body") };
}

/** The button or link on the right: which one, and where or what it does (AIRunStates.dc.html:44-48). */
function actionFor(locale: Locale, card: StateCard, actions: CardActions): Action | undefined {
  const profile = `${localePath(locale)}/profile`;
  const onboarding = `${localePath(locale)}/onboarding`; // step 1
  const blocked = actions.runBlocked;
  const actionsByCard: Partial<Record<StateCard, Action>> = {
    used: { kind: "link", href: "#ai-run-results", primary: false },
    paused: { kind: "link", href: profile, primary: false },
    noMatches: { kind: "link", href: profile, primary: false },
    correction: { kind: "link", href: profile, primary: true },
    cooldown: { kind: "button", onClick: actions.onRunCurrent, primary: true, blocked },
    unreadable: { kind: "button", onClick: actions.onTryAgainCv, primary: false },
    failed: { kind: "button", onClick: actions.onRetryRun, primary: false, blocked },
    unavailable: { kind: "button", onClick: actions.onReloadState, primary: false },
    notYet: { kind: "link", href: onboarding, primary: false },
  };
  // eslint-disable-next-line security/detect-object-injection -- `card` is this module's closed union.
  return actionsByCard[card];
}

function ActionControl({ action, label }: { readonly action: Action; readonly label: string }): ReactElement {
  const style = action.primary ? PAGE_PRIMARY_BUTTON : PAGE_SECONDARY_BUTTON;
  if (action.kind === "link") {
    return (
      <a href={action.href} className={`${style} no-underline`}>
        {label}
      </a>
    );
  }
  return (
    <button
      type="button"
      className={style}
      aria-disabled={action.blocked ? true : undefined}
      onClick={() => {
        if (!action.blocked) action.onClick();
      }}
    >
      {label}
    </button>
  );
}

/** What the running card's tracker shows: its two steps, and where the Finished hold is (FR-009, FR-010). */
export interface ProgressView {
  readonly steps: ProgressSteps;
  readonly stage: HoldStage;
}

/** The card's button or link and its label; the not-yet card has one only when the profile is what is missing. */
function cardAction(
  locale: Locale,
  card: StateCard,
  state: AIRunState,
  actions: CardActions,
): { readonly action: Action; readonly label: string } | undefined {
  // Only the profile condition has somewhere to go: the link sits at the right, like Edit profile on the paused card.
  const needsOnboarding = state.eligibility.missing.some((item) => item.condition === "onboarding");
  const action = card === "notYet" && !needsOnboarding ? undefined : actionFor(locale, card, actions);
  if (!action) return undefined;
  return { action, label: card === "notYet" ? "states.notYet.onboardingLink" : `states.${card}.action` };
}

/** The card's right side: the running card's tracker, else the action's button or link. */
function rightSide(
  locale: Locale,
  progress: ProgressView | undefined,
  action: { readonly action: Action; readonly label: string } | undefined,
): ReactNode {
  if (progress) return <AiRunProgress locale={locale} steps={progress.steps} finished={progress.stage !== "waiting"} />;
  if (action) return <ActionControl action={action.action} label={t(locale, "ai-run", action.label as Key)} />;
  return null;
}

/**
 * AIRunStates.dc.html:44-49 (and the same shape for the two states with no render): a small accent label, then a card
 * whose text block is `flex 1 1 360px` and whose action sits to its right, wrapping below it at 390 px. The running
 * card's right side is the two-step tracker where the render has its "Progress" box; the card fades as a whole once
 * the ranking ended and "Finished" has been shown.
 */
export function StateCardView({
  locale,
  card,
  state,
  actions,
  progress,
  focusTitle,
  now,
}: Readonly<{
  locale: Locale;
  card: StateCard;
  state: AIRunState;
  /** The page's clock, the one `pageCards` used, so a card and the choice of cards cannot disagree on cooldown. */
  now: Date;
  actions: CardActions;
  progress?: ProgressView | undefined;
  /** This card is the answer to the person's own request just now (a refusal): focus moves to its title. */
  focusTitle?: boolean | undefined;
}>): ReactElement {
  const title = useRef<HTMLElement>(null);
  useEffect(() => {
    if (focusTitle) focusClear(title.current);
  }, [focusTitle]);
  const copy = textFor(locale, card, state, now);
  // A run with no CV read on this page (a run without a file, or a reload mid-run) is titled without the CV (v1-28).
  const titleText =
    progress !== undefined && card === "running" && progress.steps.reading === undefined
      ? t(locale, "ai-run", "states.running.titleNoCv")
      : copy.title;
  const lines = card === "notYet" ? missingLines(locale, state) : [];
  const action = cardAction(locale, card, state, actions);
  const label = t(locale, "ai-run", `states.${card}.label` as Key);
  const right = rightSide(locale, card === "running" ? progress : undefined, action);
  const fading = progress?.stage === "fading" && card === "running";
  return (
    <div
      className={`flex flex-col gap-4${fading ? " opacity-0 motion-safe:transition-opacity motion-safe:duration-300" : ""}`}
      data-testid={`ai-run-card-${card}`}
    >
      <span className={LABEL}>{label}</span>
      <FormCard>
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex min-w-0 flex-[1_1_360px] flex-col gap-1">
            <strong ref={title} tabIndex={-1} className={`${FOCUS_MARGIN} text-text outline-none`}>
              {titleText}
            </strong>
            <p className="m-0 text-sm leading-[1.6] text-muted">{copy.body}</p>
            {lines.length > 0 && (
              <ul className="m-0 flex list-disc flex-col gap-1 pl-5 text-sm leading-[1.6] text-muted">
                {lines.map((line) => (
                  <li key={line}>{line}</li>
                ))}
              </ul>
            )}
          </div>
          {right}
        </div>
      </FormCard>
    </div>
  );
}
