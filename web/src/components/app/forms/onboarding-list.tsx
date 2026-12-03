"use client";

import { useRouter } from "next/navigation";
import type { ReactElement } from "react";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { useJobList } from "@/lib/queries/jobs";
import { useSession } from "@/lib/queries/me";
import type { components } from "@/types/api";

import { FormActions, PrimaryButton, SecondaryButton } from "./form-kit";
import { stepPath, todayPath } from "./onboarding-steps";

type Job = components["schemas"]["Job"];

/** How many of the ranked list onboarding previews; the rest wait for Today (`OnboardingList.dc.html` shows exactly three). */
const PREVIEW_COUNT = 3;

/**
 * One job as step 3 previews it (T067). Deliberately not named "Card":
 * this is a stand-in for WP15's job card, which had not landed in this
 * lane at the time of writing (see this WP's handover note) — Today
 * (WP14) and any later consolidation should replace this with WP15's
 * real card rather than keep two implementations of the source badge.
 */
function OnboardingJobPreview({ locale, job }: Readonly<{ locale: Locale; job: Job }>): ReactElement {
  const score = job.analysis?.score;
  return (
    <li className="flex flex-wrap items-start gap-4 rounded-[18px] border border-border bg-surface p-4">
      <div className="flex min-w-0 flex-1 flex-col gap-2">
        <div className="flex min-w-0 flex-wrap items-baseline gap-2">
          {/* Job text is untrusted (AGENTS.md): T028's deliberately unbreakable
              300-char fixture title has no whitespace for `flex-wrap` to break
              on, so without `break-words` it overflows this flex item and the
              viewport — caught once step 3 actually renders (review cycle 6,
              finding 1 fixed the race that previously redirected away before
              this ever painted). `JobCardActions`/`job-card.tsx` (WP15) render
              `job.title` the same way with no such guard; flagging for that
              owner rather than editing WP15's file here.
              This DIV's own `min-w-0` (the line above) is INERT, not a second
              guard: it's a flex item of the COLUMN container one level up
              (`flex-col` on the wrapping div), where the automatic minimum
              width already resolves to 0 — measured by removing it alone,
              360/360 unchanged (review cycle 7). The real guard is the
              `<span>`'s own `min-w-0 break-words` pair below, BOTH load-
              bearing (same cycle: either alone measures 3359px at 360). */}
          <span className="min-w-0 break-words font-semibold text-text">{job.title}</span>
          <span className="text-sm text-muted">{job.company}</span>
        </div>
        {job.summary !== undefined && <p className="text-sm text-muted break-words">{job.summary}</p>}
        <div className="flex flex-wrap items-center gap-2 text-xs text-muted">
          <span
            data-testid="onboarding-job-source"
            className="rounded-full border border-dashed border-border px-2 py-0.5 font-mono"
          >
            {job.source.attribution}
          </span>
          <span>{job.source.name}</span>
        </div>
        <a
          href={job.source.url}
          target="_blank"
          rel="noopener noreferrer"
          className="text-sm font-medium text-accent-text underline"
        >
          {t(locale, "onboarding", "list.openPosting")}
        </a>
      </div>
      {/* Visually separate from the job's own text (T067), not folded into the same paragraph. */}
      {score !== undefined && (
        <div
          data-testid="onboarding-job-score"
          aria-label={t(locale, "onboarding", "list.scoreLabel", { score })}
          className="flex flex-none flex-col items-center gap-0.5 rounded-[12px] border border-border bg-chip px-3 py-2"
        >
          <span className="font-display text-lg font-bold text-text">{score}</span>
        </div>
      )}
    </li>
  );
}

interface ListBodyProps {
  locale: Locale;
  isLoading: boolean;
  error: Error | null;
  jobs: Job[];
  preview: Job[];
  onAdjustPreferences: () => void;
}

/** The loading, error, empty and loaded-list states (T067 edge cases), kept apart from the page frame so each is easy to see is actually built, not assumed. */
function ListBody({
  locale,
  isLoading,
  error,
  jobs,
  preview,
  onAdjustPreferences,
}: Readonly<ListBodyProps>): ReactElement {
  if (isLoading) {
    return <p data-testid="onboarding-list-loading">{t(locale, "onboarding", "list.loading")}</p>;
  }
  if (error) {
    return <p className="text-sm text-danger">{t(locale, "onboarding", "list.error")}</p>;
  }
  if (preview.length === 0) {
    return (
      <div className="flex flex-col gap-3 rounded-[18px] border border-border bg-surface p-6">
        <p className="font-semibold text-text">{t(locale, "onboarding", "list.emptyTitle")}</p>
        <p className="text-sm text-muted">{t(locale, "onboarding", "list.emptyBody")}</p>
        <SecondaryButton type="button" onClick={onAdjustPreferences} className="self-start">
          {t(locale, "onboarding", "list.adjustPreferences")}
        </SecondaryButton>
      </div>
    );
  }
  return (
    <>
      <p className="text-sm text-muted">
        {t(locale, "onboarding", "list.count", { count: jobs.length, shown: preview.length })}
      </p>
      <ul className="flex flex-col gap-3">
        {preview.map((job) => (
          <OnboardingJobPreview key={job.id} locale={locale} job={job} />
        ))}
      </ul>
    </>
  );
}

/**
 * Step 3 (T067): the first ranked list and "Go to Today". Built from
 * `docs/design/pages/OnboardingList.dc.html`. Reads `useJobList` with
 * `sort: "match"` and previews the first `PREVIEW_COUNT` results — the
 * contract has no total-count field, so "how many matched" is reported
 * as "at least as many as loaded so far", not a true total (recorded as
 * a gap in this WP's handover note).
 */
export function OnboardingList({ locale }: Readonly<{ locale: Locale }>): ReactElement {
  const router = useRouter();
  const session = useSession();
  const { jobs, isLoading, error } = useJobList({ sort: "match" });
  const preview = jobs.slice(0, PREVIEW_COUNT);
  const hasProfile = session.data?.onboarding.has_profile ?? true;

  function goToPreferences(): void {
    router.push(stepPath(locale, "preferences"));
  }

  function goToToday(): void {
    router.push(todayPath(locale));
  }

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-col gap-2">
        <h1 className="font-display text-2xl font-bold text-text">{t(locale, "onboarding", "list.heading")}</h1>
        <p className="text-lg font-semibold text-text">{t(locale, "onboarding", "list.lead")}</p>
        {!hasProfile && (
          <p data-testid="onboarding-limited-notice" className="text-sm font-medium text-accent-text">
            {t(locale, "onboarding", "list.limitedWithoutProfile")}{" "}
            <a href={stepPath(locale, "profile")} className="underline">
              {t(locale, "onboarding", "list.addProfile")}
            </a>
          </p>
        )}
      </div>

      <ListBody
        locale={locale}
        isLoading={isLoading}
        error={error}
        jobs={jobs}
        preview={preview}
        onAdjustPreferences={goToPreferences}
      />

      <FormActions>
        <SecondaryButton type="button" onClick={goToPreferences} data-testid="onboarding-list-back">
          {t(locale, "onboarding", "list.back")}
        </SecondaryButton>
        <PrimaryButton type="button" onClick={goToToday} data-testid="onboarding-go-to-today">
          {t(locale, "onboarding", "list.goToToday")}
        </PrimaryButton>
      </FormActions>
    </div>
  );
}
