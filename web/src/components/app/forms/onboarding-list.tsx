"use client";

import { useRouter } from "next/navigation";
import type { ReactElement } from "react";

import { JobCard } from "@/components/app/job/job-card";
import { t } from "@/i18n/dictionaries";
import { formatNumber } from "@/i18n/format";
import { type Locale, localePath, localeToBcp47 } from "@/i18n/locales";
import { useJobList } from "@/lib/queries/jobs";
import { usePreferences, useSession } from "@/lib/queries/me";
import type { components } from "@/types/api";

import { ButtonLink, FormCard, SecondaryButton, StepActions, StepIntro } from "./form-kit";
import { stepPath, todayPath } from "./onboarding-steps";

type Job = components["schemas"]["Job"];

/** How many of the ranked list onboarding previews; the rest wait for Today (`OnboardingList.dc.html` shows exactly three). */
const PREVIEW_COUNT = 3;

interface ListBodyProps {
  locale: Locale;
  isLoading: boolean;
  error: Error | null;
  preview: Job[];
  country?: string | undefined;
  onAdjustPreferences: () => void;
}

/** The loading, error, empty and loaded-list states (T067 edge cases), kept apart from the page frame so each is easy to see is actually built, not assumed. */
function ListBody({
  locale,
  isLoading,
  error,
  preview,
  country,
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
      <FormCard className="flex flex-col items-start gap-3">
        <p className="m-0 font-semibold text-text">{t(locale, "onboarding", "list.emptyTitle")}</p>
        <p className="m-0 text-sm text-muted">{t(locale, "onboarding", "list.emptyBody")}</p>
        <SecondaryButton type="button" onClick={onAdjustPreferences}>
          {t(locale, "onboarding", "list.adjustPreferences")}
        </SecondaryButton>
      </FormCard>
    );
  }
  return (
    <div className="flex flex-col gap-3" data-testid="onboarding-jobs">
      {preview.map((job) => (
        <JobCard key={job.id} job={job} locale={locale} country={country} />
      ))}
    </div>
  );
}

/** "Use it from your AI assistant too": one card, the title and a line at the left, "Connect your AI" at the right. */
function AssistantCard({ locale }: Readonly<{ locale: Locale }>): ReactElement {
  return (
    <FormCard className="flex flex-wrap items-center justify-between gap-4">
      <div className="flex flex-[1_1_320px] flex-col gap-1">
        <h2 className="m-0 font-display text-lg font-bold leading-[1.2] tracking-[-0.01em] text-text">
          {t(locale, "onboarding", "list.aiHeading")}
        </h2>
        <p className="m-0 text-sm leading-[1.6] text-muted">{t(locale, "onboarding", "list.aiBody")}</p>
      </div>
      <ButtonLink tone="secondary" href={`${localePath(locale)}/connect`} data-testid="onboarding-connect-ai">
        {t(locale, "onboarding", "list.aiLink")}
      </ButtonLink>
    </FormCard>
  );
}

/** The country's name in the page's language (`Intl.DisplayNames`), or undefined when none is set. */
function countryName(locale: Locale, code: string | undefined): string | undefined {
  if (code === undefined || code === "") return undefined;
  return new Intl.DisplayNames([localeToBcp47(locale)], { type: "region" }).of(code) ?? code;
}

/**
 * Step 3 (T067): the first ranked list and "Go to Today", from `OnboardingList.dc.html`. Reads `useJobList` with
 * `sort: "match"` and previews the first `PREVIEW_COUNT` results through Today's job card, so every card carries
 * its source. "We found [N] jobs" is the response's `total`; an older payload without one falls back to the number
 * loaded, with a "+" when more pages exist.
 */
export function OnboardingList({ locale }: Readonly<{ locale: Locale }>): ReactElement {
  const router = useRouter();
  const session = useSession();
  const preferences = usePreferences();
  const { jobs, isLoading, error, hasNextPage, meta } = useJobList({ sort: "match" });
  const preview = jobs.slice(0, PREVIEW_COUNT);
  const hasProfile = session.data?.onboarding.has_profile ?? true;
  const country = countryName(locale, preferences.data?.country);
  // The response's `total` is the number of matches; without one, a list with more pages to load is "20+", never a
  // number it cannot back.
  const loaded = hasNextPage ? `${String(jobs.length)}+` : String(jobs.length);
  const count = meta.total === undefined ? loaded : formatNumber(locale, meta.total);
  const shown = preview.length;

  function goToPreferences(): void {
    router.push(stepPath(locale, "preferences"));
  }

  return (
    <div className="flex flex-col gap-6">
      <StepIntro
        title={t(locale, "onboarding", "list.heading")}
        lead={
          country === undefined
            ? t(locale, "onboarding", "list.leadNoCountry", { count, shown })
            : t(locale, "onboarding", "list.lead", { count, shown, country })
        }
      />
      {!hasProfile && (
        <p data-testid="onboarding-limited-notice" className="m-0 text-sm font-medium text-accent-text">
          {t(locale, "onboarding", "list.limitedWithoutProfile")}{" "}
          <a href={stepPath(locale, "profile")} className="underline">
            {t(locale, "onboarding", "list.addProfile")}
          </a>
        </p>
      )}

      <ListBody
        locale={locale}
        isLoading={isLoading}
        error={error}
        preview={preview}
        country={meta.country}
        onAdjustPreferences={goToPreferences}
      />
      <AssistantCard locale={locale} />

      <StepActions
        back={
          <ButtonLink tone="secondary" href={stepPath(locale, "preferences")} data-testid="onboarding-list-back">
            {t(locale, "onboarding", "list.back")}
          </ButtonLink>
        }
      >
        <ButtonLink tone="primary" href={todayPath(locale)} data-testid="onboarding-go-to-today">
          {t(locale, "onboarding", "list.goToToday")}
        </ButtonLink>
      </StepActions>
    </div>
  );
}
