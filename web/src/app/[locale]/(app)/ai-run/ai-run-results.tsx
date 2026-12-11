"use client";

import type { ReactElement, ReactNode } from "react";
import { useId } from "react";

import { FormCard } from "@/components/app/forms/form-kit";
import { SourceTag } from "@/components/app/job/source-badge";
import { PAGE_PRIMARY_BUTTON, PAGE_SECONDARY_BUTTON } from "@/components/ui/button-classes";
import { t } from "@/i18n/dictionaries";
import { formatNumber } from "@/i18n/format";
import { type Locale, localePath } from "@/i18n/locales";
import { type AIRunResult, type AIRunVote } from "@/lib/queries/ai-run";
import type { components } from "@/types/api";

import { ReviewCard } from "./ai-run-review";

type RegularItem = components["schemas"]["AIRunRegularItem"];
type AiItem = components["schemas"]["AIRunAIItem"];

const H2 = "m-0 font-display text-lg font-bold leading-[1.2] tracking-[-0.01em] text-text";
const LABEL = "text-xs font-bold tracking-[.08em] text-accent-text uppercase";
const NOTE = "m-0 text-[13px] leading-[1.6] text-muted";

/** One row: the rank, the title (a link to the job's page, as text only) and what sits under it. */
function Row({
  locale,
  rank,
  item,
  children,
}: Readonly<{ locale: Locale; rank: number; item: RegularItem | AiItem; children: ReactNode }>): ReactElement {
  return (
    <li className="flex list-none gap-3 border-b border-border py-3">
      <span className="w-6 font-display font-bold text-muted">{rank}</span>
      <div className="flex min-w-0 flex-col gap-1">
        <a
          href={`${localePath(locale)}/jobs?id=${encodeURIComponent(item.job_id)}`}
          className="relative font-semibold break-words text-text after:absolute after:inset-x-0 after:-inset-y-3 after:content-['']"
        >
          {item.title}
        </a>
        {children}
        <SourceTag source={item.source} locale={locale} />
      </div>
    </li>
  );
}

function RegularCard({ locale, items }: Readonly<{ locale: Locale; items: readonly RegularItem[] }>): ReactElement {
  return (
    <FormCard className="flex-[1_1_380px]" data-testid="ai-run-regular">
      <div className="flex flex-col gap-1.5">
        <span className={LABEL}>{t(locale, "ai-run", "results.regular")}</span>
        <ol className="m-0 p-0">
          {items.map((item, index) => (
            <Row key={item.job_id} locale={locale} rank={index + 1} item={item}>
              <span className="text-[13px] break-words text-muted">
                {t(locale, "ai-run", "results.score", {
                  company: item.company,
                  score: formatNumber(locale, Math.round(item.score)),
                })}
              </span>
            </Row>
          ))}
        </ol>
      </div>
    </FormCard>
  );
}

function AiCard({ locale, items }: Readonly<{ locale: Locale; items: readonly AiItem[] }>): ReactElement {
  return (
    <FormCard className="flex-[1_1_380px]" data-testid="ai-run-ai">
      <div className="flex flex-col gap-1.5">
        <div className="flex items-center gap-2">
          <span className={LABEL}>{t(locale, "ai-run", "results.ai")}</span>
          <span className="inline-flex items-center gap-1.5 rounded-full bg-accent-soft px-2.5 py-1 text-xs font-semibold text-accent-text">
            {t(locale, "ai-run", "results.madeByAi")}
          </span>
        </div>
        <ol className="m-0 p-0">
          {items.map((item, index) => (
            <Row key={item.job_id} locale={locale} rank={index + 1} item={item}>
              <span className="text-[13px] break-words text-muted">{item.company}</span>
              {item.reason ? (
                <p className={`${NOTE} break-words`}>{t(locale, "ai-run", "results.why", { reason: item.reason })}</p>
              ) : (
                <p className={NOTE}>{t(locale, "ai-run", "results.notRanked")}</p>
              )}
              {item.concern && (
                <p className={`${NOTE} break-words`}>
                  {t(locale, "ai-run", "results.concern", { concern: item.concern })}
                </p>
              )}
            </Row>
          ))}
        </ol>
      </div>
    </FormCard>
  );
}

const VOTES: readonly AIRunVote[] = ["regular", "ai", "same"];

/** AIRun.dc.html:49. The chosen vote takes the primary (accent) button look: the render draws no selected state. */
function VoteCard({
  locale,
  vote,
  failed,
  onVote,
}: Readonly<{
  locale: Locale;
  vote: AIRunVote | undefined;
  failed: boolean;
  onVote: (vote: AIRunVote) => void;
}>): ReactElement {
  const labelId = useId();
  return (
    <FormCard data-testid="ai-run-vote">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <strong id={labelId} className="text-text">
          {t(locale, "ai-run", "vote.question")}
        </strong>
        <div role="group" aria-labelledby={labelId} className="flex flex-wrap gap-2">
          {VOTES.map((option) => (
            <button
              key={option}
              type="button"
              aria-pressed={vote === option}
              className={vote === option ? PAGE_PRIMARY_BUTTON : PAGE_SECONDARY_BUTTON}
              onClick={() => {
                if (vote !== option) onVote(option);
              }}
            >
              {t(locale, "ai-run", `vote.${option}`)}
            </button>
          ))}
        </div>
      </div>
      {failed && (
        <p role="alert" className="mt-2 mb-0 text-sm text-danger">
          {t(locale, "ai-run", "vote.error")}
        </p>
      )}
    </FormCard>
  );
}

/** AIRun.dc.html:47-49: "3. Results", the two lists side by side (stacked at 390 px), and the vote under them. */
export function ResultsSection({
  locale,
  result,
  rankingId,
  voteFailed,
  onVote,
}: Readonly<{
  locale: Locale;
  result: AIRunResult;
  rankingId: string;
  voteFailed: boolean;
  onVote: (vote: AIRunVote) => void;
}>): ReactElement {
  return (
    <section
      id="ai-run-results"
      aria-labelledby="ai-run-results-title"
      className="flex scroll-mt-[84px] flex-col gap-5"
    >
      <h2 id="ai-run-results-title" className={H2}>
        {t(locale, "ai-run", "results.heading")}
      </h2>
      <div className="flex flex-wrap items-start gap-4">
        <RegularCard locale={locale} items={result.regular} />
        <AiCard locale={locale} items={result.ai} />
      </div>
      <VoteCard locale={locale} vote={result.vote} failed={voteFailed} onVote={onVote} />
      <ReviewCard locale={locale} rankingId={rankingId} />
    </section>
  );
}
