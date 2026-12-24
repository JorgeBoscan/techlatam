"use client";

import { useQueryClient } from "@tanstack/react-query";
import type { ReactElement, ReactNode } from "react";
import { useEffect } from "react";

import { PAGE_SECONDARY_BUTTON } from "@/components/ui/button-classes";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import {
  aiRunKeys,
  type AIRunResult,
  type AIRunState,
  consentIsCurrent,
  useAIRunResult,
  useAIRunState,
  useGrantConsent,
  useVote,
} from "@/lib/queries/ai-run";

import { useRunFlow } from "./ai-run-flow";
import { longDate } from "./ai-run-format";
import { useFinishHold } from "./ai-run-hold";
import { ResultsSection } from "./ai-run-results";
import { type PageCards, pageCards, progressSteps, type RunPhase } from "./ai-run-state";
import { type CardActions, type ProgressView, StateCardView } from "./ai-run-state-cards";
import { ConsentCard, UploadCard } from "./ai-run-upload";

/** The page column (Settings and AIRun share it): 1200 px wide, padding 32 / 24 (24 / 16 on a phone), a 20 px gap. */
function Page({ children }: { readonly children: ReactNode }): ReactElement {
  return (
    <div className="mx-auto box-border w-full max-w-[1200px] px-4 py-6 min-[641px]:px-6 min-[641px]:py-8">
      <div className="flex flex-col gap-5">{children}</div>
    </div>
  );
}

/** AIRun.dc.html:44: the title and subtitle, and the usage pill at the right (below at 390 px). */
function Header({ locale, state }: Readonly<{ locale: Locale; state?: AIRunState }>): ReactElement {
  let pill: string | undefined;
  if (state) {
    const date = longDate(locale, state.resets_on);
    pill =
      state.limit === undefined
        ? t(locale, "ai-run", "pill.unlimited", { used: state.used, date })
        : t(locale, "ai-run", "pill.limited", { used: state.used, limit: state.limit, date });
  }
  return (
    <div className="flex flex-wrap items-end justify-between gap-3">
      <div className="flex flex-col gap-1.5">
        <h1 className="m-0 font-display text-[30px] leading-[1.1] font-bold tracking-[-0.02em] text-text min-[641px]:text-[34px]">
          {t(locale, "ai-run", "title")}
        </h1>
        <p className="m-0 text-[15px] leading-[1.6] text-muted">{t(locale, "ai-run", "subtitle")}</p>
      </div>
      {pill && (
        <span className="inline-flex items-center gap-1.5 rounded-full bg-accent-soft px-2.5 py-1 text-xs font-semibold text-accent-text">
          {pill}
        </span>
      )}
    </div>
  );
}

/** While the state still says `running` and the ranking ended, the state is read again this often, up to this many times. */
const STATE_REREAD_MS = 2000;
const STATE_REREAD_MAX = 15;

/** The ranking this page follows: the one just started, else the server's latest that did not fail. */
function useFollowedRanking(state: AIRunState, startedId: string | undefined) {
  const queryClient = useQueryClient();
  const latest = state.latest_ranking;
  const rankingId = startedId ?? (latest && latest.status !== "failed" ? latest.id : undefined);
  const result = useAIRunResult(rankingId);
  const vote = useVote(rankingId);
  const status = result.data?.status;

  // A ranking that ended while the state still says `running`: read the state again until it agrees (FR-008).
  useEffect(() => {
    if (state.state !== "running" || (status !== "done" && status !== "failed")) return;
    const read = (): void => {
      void queryClient.invalidateQueries({ queryKey: aiRunKeys.state() });
    };
    let left = STATE_REREAD_MAX;
    read();
    const timer = setInterval(() => {
      left -= 1;
      if (left <= 0) clearInterval(timer);
      else read();
    }, STATE_REREAD_MS);
    return () => {
      clearInterval(timer);
    };
  }, [queryClient, status, state.state]);

  return { id: rankingId, result: result.data, status, failedToLoad: result.isError, vote };
}

/** The run request in flight, or a start still waiting for its ranking's first answer; the old answer is ignored then. */
function runPhase(
  flow: ReturnType<typeof useRunFlow>,
  ranking: ReturnType<typeof useFollowedRanking>,
): { phase: RunPhase | undefined; rankingStatus: AIRunResult["status"] | undefined } {
  if (flow.phase) return { phase: flow.phase, rankingStatus: undefined };
  const waiting = flow.rankingId !== undefined && ranking.status === undefined && !ranking.failedToLoad;
  return { phase: waiting ? "starting" : undefined, rankingStatus: ranking.status };
}

/**
 * What the progress card and the results follow (T011, T012): the run request in flight, or a start that has no answer
 * for its ranking yet, is a phase; while one is in flight the followed ranking's old answer (a previous run's) is
 * ignored. The hold keeps the card on screen for "Finished" and the fade before the results render. The cards still come
 * from `pageCards`, the one table.
 */
function useRunPage(
  state: AIRunState,
  flow: ReturnType<typeof useRunFlow>,
  ranking: ReturnType<typeof useFollowedRanking>,
): { page: PageCards; progress: ProgressView; showResults: boolean; now: Date } {
  const { phase, rankingStatus } = runPhase(flow, ranking);
  const running = phase !== undefined || rankingStatus === "running" || state.state === "running";
  const stage = useFinishHold(running && rankingStatus !== "done", rankingStatus === "done");
  const finishing = stage === "finished" || stage === "fading";
  const now = new Date();
  const page = pageCards({ state, now, rankingStatus, refusal: flow.outcome.card, phase, finishing });
  const steps = progressSteps({
    phase,
    rankingStatus,
    stateRunning: state.state === "running",
    readCv: flow.readFile,
  });
  return {
    page,
    progress: { steps, stage: finishing ? stage : "waiting" },
    showResults: rankingStatus === "done" && stage === "results",
    now,
  };
}

function Loaded({ locale, state }: Readonly<{ locale: Locale; state: AIRunState }>): ReactElement {
  const queryClient = useQueryClient();
  const grant = useGrantConsent();
  const flow = useRunFlow();
  const ranking = useFollowedRanking(state, flow.rankingId);
  const { page, progress, showResults, now } = useRunPage(state, flow, ranking);
  const consentGiven = consentIsCurrent(state);
  const actions: CardActions = {
    onRunCurrent: () => void flow.run(undefined),
    onRetryRun: () => void flow.run(undefined),
    onTryAgainCv: flow.clear,
    onReloadState: () => {
      flow.clear();
      void queryClient.invalidateQueries({ queryKey: aiRunKeys.state() });
    },
    runBlocked: !consentGiven || flow.busy,
  };

  return (
    <Page>
      <Header locale={locale} state={state} />
      {page.cards.map((card) => (
        <StateCardView
          key={card}
          locale={locale}
          card={card}
          state={state}
          now={now}
          actions={actions}
          progress={card === "running" ? progress : undefined}
          focusTitle={card === flow.outcome.card}
        />
      ))}
      {page.showConsent && (
        <ConsentCard
          locale={locale}
          processor={state.processor}
          pending={grant.isPending}
          given={consentGiven}
          grantedAt={state.consent.granted_at}
          failed={grant.isError}
          onGrant={() => {
            grant.mutate();
          }}
        />
      )}
      {page.showUpload && (
        <UploadCard
          locale={locale}
          consentGiven={consentGiven}
          busy={flow.busy}
          fileRequired={page.fileRequired}
          file={flow.file}
          onFile={flow.setFile}
          error={flow.outcome.file ?? (flow.outcome.other ? "other" : undefined)}
          onRun={(file) => void flow.run(file)}
        />
      )}
      {ranking.id && ranking.result && showResults && (
        <ResultsSection
          locale={locale}
          result={ranking.result}
          rankingId={ranking.id}
          voteFailed={ranking.vote.isError}
          onVote={(next) => {
            ranking.vote.mutate(next);
          }}
        />
      )}
    </Page>
  );
}

/** `GET /v1/ai-run` decides everything; this only waits for it and says so when it cannot answer. */
export function AiRunView({ locale }: Readonly<{ locale: Locale }>): ReactElement {
  const state = useAIRunState();
  if (state.data) return <Loaded locale={locale} state={state.data} />;
  return (
    <Page>
      <Header locale={locale} />
      {state.isError ? (
        <div role="alert" className="flex flex-wrap items-center gap-3 text-sm text-danger">
          {t(locale, "ai-run", "loadError")}
          <button
            type="button"
            className={PAGE_SECONDARY_BUTTON}
            onClick={() => {
              void state.refetch();
            }}
          >
            {t(locale, "ai-run", "retry")}
          </button>
        </div>
      ) : (
        <p role="status" className="m-0 text-sm text-muted">
          {t(locale, "ai-run", "loading")}
        </p>
      )}
    </Page>
  );
}
