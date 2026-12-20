"use client";

import { useSearchParams } from "next/navigation";
import type { ReactElement, ReactNode } from "react";
import { Suspense, useEffect, useRef, useState } from "react";

import { PAGE_PRIMARY_BUTTON, PAGE_SECONDARY_BUTTON } from "@/components/ui/button-classes";
import { t } from "@/i18n/dictionaries";
import { type Locale, localePath } from "@/i18n/locales";
import { useJob } from "@/lib/queries/jobs";
import {
  pausedStateRead,
  type Tailoring,
  type TailoringState,
  useTailor,
  useTailoringState,
} from "@/lib/queries/tailor";

import { Cards, ChangesCard, ContactNoteCard, LINK, OriginalCvCard, TailoredCvCard } from "./tailor-cards";
import { downloadCv, type FileKind } from "./tailor-download";
import { fileLabels, fileName } from "./tailor-format";
import {
  type RunStatus,
  screenForState,
  type TailorCard,
  tailoringsLeft,
  type TailorScreen,
  tailorScreen,
} from "./tailor-state";
import { actionFor, resetDay, TailorConsentCard, TailorStateCard } from "./tailor-state-cards";

/** The page column (the AI run and Settings share it): 1200 px wide, padding 32 / 24 (24 / 16 on a phone), a 20 px gap. */
function Page({ children }: { readonly children: ReactNode }): ReactElement {
  return (
    <div className="mx-auto box-border w-full max-w-[1200px] px-4 py-6 min-[641px]:px-6 min-[641px]:py-8">
      <div className="flex flex-col gap-5">{children}</div>
    </div>
  );
}

interface HeaderProps {
  readonly locale: Locale;
  readonly jobId: string | undefined;
  readonly job: { readonly title: string; readonly company: string } | undefined;
  readonly allowance: Tailoring["allowance"] | undefined;
  readonly actions?: ReactNode;
}

/** Tailoring.dc.html:44-45: the back link, then the title and subtitle with the buttons at the right (below at 390 px). */
function Header({ locale, jobId, job, allowance, actions }: HeaderProps): ReactElement {
  const left = allowance ? tailoringsLeft(allowance) : undefined;
  const parts = [
    job ? t(locale, "tailor", "subtitle.job", { title: job.title, company: job.company }) : undefined,
    allowance && left !== undefined && allowance.limit !== undefined
      ? t(locale, "tailor", "subtitle.left", { left, limit: allowance.limit })
      : undefined,
  ].filter(Boolean);
  const back = jobId ? `${localePath(locale)}/jobs?id=${encodeURIComponent(jobId)}` : `${localePath(locale)}/today`;
  return (
    <>
      <a href={back} className={LINK}>
        {t(locale, "tailor", "back")}
      </a>
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div className="flex min-w-0 flex-col gap-1.5">
          <h1 className="m-0 font-display text-[30px] leading-[1.1] font-bold tracking-[-0.02em] text-text min-[641px]:text-[34px]">
            {t(locale, "tailor", "title")}
          </h1>
          {parts.length > 0 && (
            <p className="m-0 text-sm leading-[1.6] wrap-anywhere text-muted">{parts.join(" · ")}</p>
          )}
        </div>
        {actions}
      </div>
    </>
  );
}

interface ResultProps {
  readonly locale: Locale;
  readonly result: Tailoring;
  readonly job: { readonly title: string; readonly company: string };
  readonly regenerate: () => void;
  readonly canRegenerate: boolean;
}

/** The three buttons of the header. A download builds the file here; a build that fails says so and can be tried again. */
function ResultButtons({ locale, result, job, regenerate, canRegenerate }: ResultProps): ReactElement {
  const [building, setBuilding] = useState<FileKind | undefined>();
  const [failed, setFailed] = useState(false);
  const download = (kind: FileKind): void => {
    if (building) return;
    setBuilding(kind);
    setFailed(false);
    downloadCv(kind, result.content, fileLabels(locale), fileName(kind, job.company, job.title))
      .catch(() => {
        setFailed(true);
      })
      .finally(() => {
        setBuilding(undefined);
      });
  };
  return (
    <div className="flex flex-col items-end gap-2">
      <div className="flex flex-wrap gap-2">
        <button
          type="button"
          className={PAGE_SECONDARY_BUTTON}
          aria-disabled={canRegenerate ? undefined : true}
          onClick={() => {
            if (canRegenerate) regenerate();
          }}
        >
          {t(locale, "tailor", "actions.regenerate")}
        </button>
        <button
          type="button"
          className={PAGE_PRIMARY_BUTTON}
          aria-disabled={building ? true : undefined}
          onClick={() => {
            download("docx");
          }}
        >
          {t(locale, "tailor", "actions.downloadDocx")}
        </button>
        <button
          type="button"
          className={PAGE_SECONDARY_BUTTON}
          aria-disabled={building ? true : undefined}
          onClick={() => {
            download("pdf");
          }}
        >
          {t(locale, "tailor", "actions.downloadPdf")}
        </button>
      </div>
      {failed && (
        <p role="alert" className="m-0 text-sm text-danger">
          {t(locale, "tailor", "actions.downloadError")}
        </p>
      )}
    </div>
  );
}

function ResultView(props: ResultProps & { readonly jobId: string }): ReactElement {
  const { locale, result, job, jobId } = props;
  return (
    <Page>
      <Header
        locale={locale}
        jobId={jobId}
        job={job}
        allowance={result.allowance}
        actions={<ResultButtons {...props} />}
      />
      <Cards>
        <OriginalCvCard locale={locale} content={result.original} />
        <TailoredCvCard locale={locale} result={result} title={job.title} company={job.company} />
      </Cards>
      <ChangesCard locale={locale} result={result} />
      <ContactNoteCard locale={locale} />
    </Page>
  );
}

/**
 * Runs the tailoring once when the page opens and it is allowed. Every run spends one of the month's tailorings, so
 * the ref (not the effect's dependencies) is what says it already ran: a re-render, a refocus or a strict-mode double
 * effect never runs it again, and the mutation does not retry. "Regenerate" and the error card's button run it again
 * on purpose.
 */
function useAutoTailor(jobId: string, state: TailoringState | undefined): ReturnType<typeof useTailor> {
  const tailor = useTailor(jobId);
  const started = useRef(false);
  const { mutate } = tailor;
  const ready = state !== undefined && screenForState(state) === "ready";
  useEffect(() => {
    if (!ready || started.current) return;
    started.current = true;
    mutate();
  }, [ready, mutate]);
  return tailor;
}

/** Until the state is read: a line saying so, the paused card (a pause code on this read; the service pause allows it since v1-46), or the error with a way to read it again. */
function StateRead({
  locale,
  state,
  jobId,
}: Readonly<{ locale: Locale; state: ReturnType<typeof useTailoringState>; jobId: string }>): ReactElement {
  if (pausedStateRead(state.error)) {
    return (
      <TailorStateCard locale={locale} card="paused" action={actionFor(locale, "paused", jobId, () => undefined)} />
    );
  }
  if (!state.isError) {
    return (
      <p role="status" className="m-0 text-sm text-muted">
        {t(locale, "tailor", "stateLoading")}
      </p>
    );
  }
  return (
    <div role="alert" className="flex flex-wrap items-center gap-3 text-sm text-danger">
      {t(locale, "tailor", "stateError")}
      <button
        type="button"
        className={PAGE_SECONDARY_BUTTON}
        onClick={() => {
          void state.refetch();
        }}
      >
        {t(locale, "tailor", "retry")}
      </button>
    </div>
  );
}

/** What the page shows now. A job that cannot be read is not found; a result waits for the job's title and company. */
function screenOf(
  state: TailoringState,
  tailor: ReturnType<typeof useTailor>,
  job: ReturnType<typeof useJob>,
): { screen: TailorScreen; card: TailorCard | "consent" } {
  const screen = job.isError ? "notFound" : tailorScreen(state, runStatus(tailor));
  if (screen === "result" || screen === "consent") return { screen, card: screen === "result" ? "loading" : "consent" };
  return { screen, card: screen };
}

const runStatus = (tailor: ReturnType<typeof useTailor>): RunStatus => ({
  hasResult: tailor.data !== undefined,
  pending: tailor.isPending,
  error: tailor.error,
});

function TailorForJob({ locale, jobId }: Readonly<{ locale: Locale; jobId: string }>): ReactElement {
  const state = useTailoringState();
  const tailor = useAutoTailor(jobId, state.data);
  const jobQuery = useJob(jobId);
  const job = jobQuery.data;
  const header = { locale, jobId, job, allowance: tailor.data?.allowance ?? state.data?.allowance };
  if (!state.data) {
    return (
      <Page>
        <Header {...header} />
        <StateRead locale={locale} state={state} jobId={jobId} />
      </Page>
    );
  }
  const { screen, card } = screenOf(state.data, tailor, jobQuery);
  if (screen === "result" && tailor.data && job) {
    return (
      <ResultView
        locale={locale}
        jobId={jobId}
        result={tailor.data}
        job={job}
        regenerate={() => {
          tailor.mutate();
        }}
        canRegenerate={tailoringsLeft(tailor.data.allowance) !== 0 && !tailor.isPending}
      />
    );
  }
  return (
    <Page>
      <Header {...header} />
      {card === "consent" ? (
        <TailorConsentCard locale={locale} />
      ) : (
        <TailorStateCard
          locale={locale}
          card={card}
          action={actionFor(locale, card, jobId, () => {
            tailor.mutate();
          })}
          date={resetDay(locale, state.data.allowance.resets_at)}
        />
      )}
    </Page>
  );
}

function FromUrl({ locale }: Readonly<{ locale: Locale }>): ReactElement {
  const id = useSearchParams().get("id") ?? undefined;
  // Keyed by the job: another job is another page, with its own one run.
  if (!id) {
    return (
      <Page>
        <Header locale={locale} jobId={undefined} job={undefined} allowance={undefined} />
        <TailorStateCard
          locale={locale}
          card="notFound"
          action={actionFor(locale, "notFound", undefined, () => undefined)}
        />
      </Page>
    );
  }
  return <TailorForJob key={id} locale={locale} jobId={id} />;
}

/** The tailoring page (F22), built from `docs/design/pages/Tailoring.dc.html`. Reads `?id=` like the job detail does. */
export function TailorView({ locale }: Readonly<{ locale: Locale }>): ReactElement {
  return (
    <Suspense fallback={null}>
      <FromUrl locale={locale} />
    </Suspense>
  );
}
