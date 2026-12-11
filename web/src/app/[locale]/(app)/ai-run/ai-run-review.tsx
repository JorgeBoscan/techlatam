"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { ReactElement } from "react";
import { useId, useState } from "react";

import { PAGE_PRIMARY_BUTTON } from "@/components/ui/button-classes";
import { t, tPlural } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { apiClient } from "@/lib/api-client";
import { aiRunKeys } from "@/lib/queries/ai-run";
import { useSession } from "@/lib/queries/me";
import type { components } from "@/types/api";

type ReviewState = components["schemas"]["ServiceReviewState"];

const MAX_COMMENT = 500;
/** The counter shows from here, so a person is told before the limit, not at it. */
const COUNTER_FROM = 450;
const STARS = [1, 2, 3, 4, 5] as const;
const NOTE = "m-0 text-xs leading-[1.6] text-muted";

const SHOWN: ReadonlySet<ReviewState["state"]> = new Set(["offer", "sent", "locked"]);

const reviewKey = (id: string) => [...aiRunKeys.all, "review", id] as const;

/**
 * `GET /v1/ai-run/{id}/review`. Never asked for an admin (they do not review; the server answers `none` as well), and
 * a failure is only a missing card: the page never waits for it.
 */
function useReview(rankingId: string, enabled: boolean) {
  return useQuery({
    queryKey: reviewKey(rankingId),
    queryFn: () => apiClient.request("/v1/ai-run/{id}/review", "get", { params: { path: { id: rankingId } } }),
    enabled,
    retry: false,
    staleTime: Infinity,
  });
}

/** Send, edit or dismiss; the server's answer (or the dismissal) replaces the cached state. */
function useReviewActions(rankingId: string) {
  const queryClient = useQueryClient();
  const set = (state: ReviewState) => {
    queryClient.setQueryData(reviewKey(rankingId), state);
  };
  const send = useMutation({
    mutationFn: (body: { stars: number; comment?: string }) =>
      apiClient.request("/v1/ai-run/{id}/review", "put", { params: { path: { id: rankingId } }, body }),
    onSuccess: set,
  });
  const dismiss = useMutation({
    mutationFn: () =>
      apiClient.request("/v1/ai-run/{id}/review/dismiss", "post", { params: { path: { id: rankingId } } }),
    onSuccess: () => {
      set({ state: "dismissed" });
    },
  });
  return { send, dismiss };
}

function Stars({
  locale,
  value,
  readOnly,
  onChange,
}: Readonly<{ locale: Locale; value: number; readOnly: boolean; onChange: (stars: number) => void }>): ReactElement {
  const name = useId();
  return (
    <fieldset
      role="radiogroup"
      aria-readonly={readOnly}
      className="m-0 flex flex-wrap items-center gap-x-1 gap-y-[21px] border-none p-0"
    >
      <legend className="pb-1.5 text-[13px] font-semibold text-text">
        {t(locale, "ai-run", "review.ratingLabel")}
      </legend>
      {STARS.map((n) => (
        // The label wraps the radio and is the tap target: 44 px high, with negative margins so the first row keeps the
        // render's height and the radio and its text stay where AIRun.dc.html:52 puts them. Where the stars wrap (a
        // phone) the rows are 44 px apart, so the targets touch and never overlap; a tap on one star can never land on
        // another. From 641 px the five share one row, as drawn.
        <label
          key={n}
          className={`-my-[10.5px] mr-2.5 inline-flex min-h-11 items-center gap-1 text-sm text-text ${readOnly ? "cursor-default" : "cursor-pointer"}`}
        >
          <input
            type="radio"
            name={name}
            checked={value === n}
            onChange={() => {
              if (!readOnly) onChange(n);
            }}
            className="m-[3px_3px_0_5px] size-5 accent-accent"
          />
          {tPlural(locale, "ai-run", "review.stars", n)}
        </label>
      ))}
    </fieldset>
  );
}

function CommentField({
  locale,
  value,
  readOnly,
  onChange,
}: Readonly<{ locale: Locale; value: string; readOnly: boolean; onChange: (text: string) => void }>): ReactElement {
  const id = useId();
  return (
    <>
      <label htmlFor={id} className="text-[13px] font-semibold text-text">
        {t(locale, "ai-run", "review.commentLabel")}
      </label>
      <textarea
        id={id}
        rows={3}
        maxLength={MAX_COMMENT}
        value={value}
        readOnly={readOnly}
        onChange={(event) => {
          onChange(event.target.value);
        }}
        className="rounded-lg border border-border bg-surface p-2.5 font-[inherit] text-sm text-text"
      />
      {!readOnly && value.length >= COUNTER_FROM && (
        <p className={`${NOTE} text-right`}>
          {value.length} / {MAX_COMMENT}
        </p>
      )}
    </>
  );
}

/** The button's words: Send review, then Update review once it is sent, and Sending… while the request runs. */
function sendLabel(sent: boolean, pending: boolean): "review.sending" | "review.update" | "review.send" {
  if (pending) return "review.sending";
  return sent ? "review.update" : "review.send";
}

/** What sits under the button: why Send did nothing, a failure, the sent note and the privacy (or locked) note. */
function Notes({
  locale,
  state,
  missing,
  failed,
}: Readonly<{ locale: Locale; state: ReviewState["state"]; missing: boolean; failed: boolean }>): ReactElement {
  return (
    <>
      {missing && (
        <p role="alert" className="m-0 text-sm text-danger">
          {t(locale, "ai-run", "review.ratingRequired")}
        </p>
      )}
      {failed && (
        <p role="alert" className="m-0 text-sm text-danger">
          {t(locale, "ai-run", "review.error")}
        </p>
      )}
      {state === "sent" && (
        <p role="status" className={NOTE}>
          {t(locale, "ai-run", "review.sent")}
        </p>
      )}
      <p className={NOTE}>{t(locale, "ai-run", state === "locked" ? "review.locked" : "review.privacy")}</p>
    </>
  );
}

/**
 * The service review card (AIRun.dc.html:50-55), below the results. `offer` is the render. `sent` is the same card with
 * the values filled in and an "Update review" button; `locked` shows them read-only with no button (both maintainer
 * approved 2026-12-10, no render: same card, design-system classes only).
 */
function Card({
  locale,
  rankingId,
  review,
}: Readonly<{ locale: Locale; rankingId: string; review: ReviewState }>): ReactElement {
  const [stars, setStars] = useState(review.stars ?? 0);
  const [comment, setComment] = useState(review.comment ?? "");
  const [missing, setMissing] = useState(false);
  const { send, dismiss } = useReviewActions(rankingId);
  const titleId = useId();
  const locked = review.state === "locked";

  const submit = () => {
    if (send.isPending) return;
    setMissing(stars < 1);
    if (stars < 1) return;
    const text = comment.trim();
    send.mutate({ stars, ...(text ? { comment: text } : {}) });
  };

  return (
    <section
      aria-labelledby={titleId}
      data-testid="ai-run-review"
      className="flex flex-col gap-3 rounded-[18px] border border-accent p-5"
    >
      <div className="flex flex-wrap justify-between gap-3">
        <h2 id={titleId} className="m-0 font-display text-lg leading-[1.2] font-bold tracking-[-0.01em] text-text">
          {t(locale, "ai-run", "review.title")}
        </h2>
        {review.state === "offer" && (
          <button
            type="button"
            className="relative min-h-8 cursor-pointer border-none bg-transparent font-[inherit] text-muted after:absolute after:-inset-y-1.5 after:inset-x-0 after:content-['']"
            onClick={() => {
              dismiss.mutate();
            }}
          >
            {t(locale, "ai-run", "review.notNow")}
          </button>
        )}
      </div>
      <Stars locale={locale} value={stars} readOnly={locked} onChange={setStars} />
      <CommentField locale={locale} value={comment} readOnly={locked} onChange={setComment} />
      {!locked && (
        <div>
          <button type="button" className={PAGE_PRIMARY_BUTTON} aria-disabled={send.isPending} onClick={submit}>
            {t(locale, "ai-run", sendLabel(review.state === "sent", send.isPending))}
          </button>
        </div>
      )}
      <Notes locale={locale} state={review.state} missing={missing} failed={send.isError || dismiss.isError} />
    </section>
  );
}

/**
 * The review prompt of one ranking. It shows only for `offer`, `sent` and `locked`: not for an admin (never asked), not
 * after "Not now", not while loading and not when the request fails, so it can never hold the page up.
 */
export function ReviewCard({
  locale,
  rankingId,
}: Readonly<{ locale: Locale; rankingId: string }>): ReactElement | null {
  const session = useSession();
  const review = useReview(rankingId, session.data !== undefined && session.data.role !== "admin");
  const data = review.data;

  if (session.data?.role === "admin" || !data || !SHOWN.has(data.state)) return null;
  return <Card key={rankingId} locale={locale} rankingId={rankingId} review={data} />;
}
