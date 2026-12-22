"use client";

import "./onboarding-cv-card.css";

import type { ReactElement, ReactNode } from "react";
import { useEffect, useRef } from "react";

import { focusClear } from "@/app/[locale]/(app)/ai-run/ai-run-focus";
import { joinNames } from "@/app/[locale]/(app)/ai-run/ai-run-format";
import { FilePicker } from "@/app/[locale]/(app)/ai-run/ai-run-upload";
import { CheckboxRow } from "@/components/app/list/filters/checkbox-group";
import { cn } from "@/components/ui/cn";
import { t } from "@/i18n/dictionaries";
import { type Locale, localePath } from "@/i18n/locales";

import type { CvStep } from "./onboarding-cv-state";
import type { OnboardingCv } from "./use-onboarding-cv";

// docs/design/pages/CvUpload.dc.html: the card under the four option cards, in its seven states. The maintainer's
// deviations from the render (2026-12-20/21): TXT is accepted, the consent wording is the monthly AI run page's, the
// line after consent points to the Privacy center, and the paused card is one neutral card with no date.

const H2 = "m-0 font-display text-lg font-bold leading-[1.2] tracking-[-0.01em] text-text";
const BUTTON =
  "inline-flex min-h-11 cursor-pointer items-center justify-center gap-2 rounded-xl border px-[18px] py-3 text-[15px] font-semibold whitespace-nowrap focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent-text disabled:cursor-not-allowed disabled:opacity-50 aria-disabled:cursor-not-allowed aria-disabled:opacity-60";
const PRIMARY = `${BUTTON} border-accent bg-accent text-on-accent`;
const SECONDARY = `${BUTTON} border-border bg-surface text-text`;
const COLUMN = "flex flex-col gap-3.5";
const NOTICE = "flex items-start gap-3 rounded-xl px-4 py-3.5 text-text";
const NOTICE_TEXT = "flex min-w-0 flex-col gap-1";
const BODY = "m-0 text-sm leading-[1.6]";
const ICON = {
  "aria-hidden": true,
  viewBox: "0 0 24 24",
  fill: "none",
  stroke: "currentColor",
  strokeLinecap: "round",
  strokeLinejoin: "round",
} as const;

function FileIcon(): ReactElement {
  return (
    <span className="flex text-accent-text">
      <svg {...ICON} width="22" height="22" strokeWidth="2">
        <path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8z" />
        <path d="M14 3v5h5" />
      </svg>
    </span>
  );
}

type Tone = "done" | "alert" | "neutral";

const WARNING_PATH = (
  <>
    <path d="M12 3l10 18H2z" />
    <path d="M12 10v5M12 18h.01" />
  </>
);
const INFO_PATH = (
  <>
    <circle cx="12" cy="12" r="9" />
    <path d="M12 11v5M12 8h.01" />
  </>
);

/** How each tone of the render looks: its role, fill, icon colour, icon stroke and icon. */
function toneOf(tone: Tone) {
  switch (tone) {
    case "done":
      return {
        role: "status",
        fill: "bg-accent-soft",
        color: "text-accent-text",
        stroke: "2.4",
        path: <path d="M5 12l5 5 9-10" />,
      } as const;
    case "alert":
      return {
        role: "alert",
        fill: "bg-danger-soft",
        color: "text-danger",
        stroke: "2.2",
        path: WARNING_PATH,
      } as const;
    case "neutral":
      return { role: undefined, fill: "bg-panel", color: "text-muted", stroke: "2", path: INFO_PATH } as const;
  }
}

/** The status, alert and paused boxes of the render: an icon, a bold line and a paragraph. */
function Notice({
  tone,
  title,
  children,
}: Readonly<{ tone: Tone; title: string; children?: ReactNode }>): ReactElement {
  const look = toneOf(tone);
  return (
    <div role={look.role} className={cn(NOTICE, look.fill)}>
      <span className={cn("mt-0.5 flex flex-none", look.color)}>
        <svg {...ICON} width="20" height="20" strokeWidth={look.stroke}>
          {look.path}
        </svg>
      </span>
      <div className={NOTICE_TEXT}>
        <strong className="text-[15px]">{title}</strong>
        {children && <p className={`${BODY} text-text`}>{children}</p>}
      </div>
    </div>
  );
}

type Props = Readonly<{ locale: Locale; cv: OnboardingCv }>;

function Consent({ locale, cv }: Props): ReactElement {
  const names = cv.processor?.hosts.map((host) => host.name) ?? [];
  const hosts = names.length > 0 ? joinNames(locale, names) : t(locale, "ai-run", "consent.hostsFallback");
  return (
    <div className={COLUMN}>
      <h2 className={H2}>{t(locale, "onboarding", "profile.cv.consentHeading")}</h2>
      <p className="m-0 text-[15px] leading-[1.6] text-muted">{t(locale, "ai-run", "consent.body", { hosts })}</p>
      <CheckboxRow
        compact={false}
        label={t(locale, "ai-run", "consent.checkbox")}
        checked={cv.agreed}
        onChange={cv.setAgreed}
      />
      {cv.consentFailed && (
        <p role="alert" className="m-0 text-sm text-danger">
          {t(locale, "ai-run", "consent.error")}
        </p>
      )}
      <div className="flex flex-wrap items-center gap-2.5">
        <button type="button" className={PRIMARY} disabled={!cv.agreed || cv.consentPending} onClick={cv.grantConsent}>
          {t(locale, "onboarding", "profile.cv.consentContinue")}
        </button>
        <button type="button" className={SECONDARY} onClick={cv.leave}>
          {t(locale, "onboarding", "profile.cv.consentDecline")}
        </button>
        <a
          href={`${localePath(locale)}/privacy`}
          className="inline-flex min-h-11 items-center text-sm text-accent-text underline-offset-2 hover:underline"
        >
          {t(locale, "ai-run", "consent.policy")}
        </a>
      </div>
    </div>
  );
}

/** The choose state and the bad-file state: the drop zone, the reminder and "Read my CV". */
function Choose({ locale, cv }: Props): ReactElement {
  const bad = cv.step === "badfile";
  return (
    <div className={COLUMN}>
      <h2 className={H2}>{t(locale, "onboarding", "profile.cv.chooseHeading")}</h2>
      {bad && (
        <Notice tone="alert" title={t(locale, "onboarding", "profile.cv.badTitle")}>
          {t(locale, "onboarding", "profile.cv.badBody", { name: cv.badName ?? "" })}
        </Notice>
      )}
      <FilePicker
        locale={locale}
        file={cv.file}
        onPick={cv.pick}
        onReject={cv.reject}
        rejected={bad}
        labels={{
          drop: t(locale, "onboarding", "profile.cv.drop"),
          hint: t(locale, "onboarding", "profile.cv.hint"),
        }}
      />
      {!bad && (
        <p className="m-0 text-[13px] leading-[1.6] text-muted">
          {t(locale, "onboarding", "profile.cv.reminder")} {t(locale, "onboarding", "profile.cv.consentGiven")}{" "}
          <a
            href={`${localePath(locale)}/privacy-center`}
            className="text-accent-text underline-offset-2 hover:underline"
          >
            {t(locale, "onboarding", "profile.cv.privacyCenter")}
          </a>
          .
        </p>
      )}
      <div className="flex flex-wrap gap-2.5">
        <button
          type="button"
          className={PRIMARY}
          aria-disabled={cv.file ? undefined : true}
          onClick={() => {
            if (cv.file) cv.read();
          }}
        >
          {t(locale, "onboarding", "profile.cv.read")}
        </button>
      </div>
    </div>
  );
}

function Reading({ locale, cv }: Props): ReactElement {
  const kb = Math.max(1, Math.round((cv.file?.size ?? 0) / 1024));
  return (
    <div aria-busy="true" className={COLUMN}>
      <h2 className={H2}>{t(locale, "onboarding", "profile.cv.readingHeading")}</h2>
      <div className="flex items-center gap-3 rounded-xl border border-border px-3.5 py-3">
        <FileIcon />
        <div className="flex min-w-0 flex-1 flex-col">
          <strong className="truncate text-sm">{cv.file?.name}</strong>
          <span className="text-[13px] text-muted">{t(locale, "onboarding", "profile.cv.sizeKb", { n: kb })}</span>
        </div>
      </div>
      <div
        role="progressbar"
        aria-label={t(locale, "onboarding", "profile.cv.progressLabel")}
        className="relative h-2 overflow-hidden rounded-full bg-panel"
      >
        <div className="onboarding-cv-bar" />
      </div>
      <p role="status" className="m-0 text-sm leading-[1.6] text-muted">
        {t(locale, "onboarding", "profile.cv.readingNote")}
      </p>
      <div>
        <button type="button" className={SECONDARY} onClick={cv.cancel}>
          {t(locale, "onboarding", "profile.cv.cancel")}
        </button>
      </div>
    </div>
  );
}

function Done({ locale, cv }: Props): ReactElement {
  return (
    <div className={COLUMN}>
      <Notice tone="done" title={t(locale, "onboarding", "profile.cv.doneTitle")}>
        {t(locale, "onboarding", "profile.cv.doneBody")}
      </Notice>
      <div className="flex flex-wrap gap-2.5">
        <button type="button" className={SECONDARY} onClick={cv.different}>
          {t(locale, "onboarding", "profile.cv.different")}
        </button>
      </div>
    </div>
  );
}

function failedBodyKey(why: "used" | "blocked" | "other") {
  switch (why) {
    case "used":
      return "profile.cv.failedUsed";
    case "blocked":
      return "profile.cv.failedBlocked";
    case "other":
      return "profile.cv.failedBody";
  }
}

function Failed({ locale, cv }: Props): ReactElement {
  const why = cv.failure?.why ?? "other";
  return (
    <div className={COLUMN}>
      <Notice tone="alert" title={t(locale, "onboarding", "profile.cv.failedTitle")}>
        {t(locale, "onboarding", failedBodyKey(why))}
      </Notice>
      <div className="flex flex-wrap gap-2.5">
        {cv.failure?.retry !== false && (
          <button type="button" className={PRIMARY} onClick={cv.read}>
            {t(locale, "onboarding", "profile.cv.tryAgain")}
          </button>
        )}
        <button type="button" className={SECONDARY} onClick={cv.leave}>
          {t(locale, "onboarding", "profile.cv.another")}
        </button>
      </div>
    </div>
  );
}

function Paused({ locale, cv }: Props): ReactElement {
  return (
    <div className={COLUMN}>
      <Notice tone="neutral" title={t(locale, "onboarding", "profile.cv.pausedTitle")}>
        {t(locale, "onboarding", "profile.cv.pausedBody")}
      </Notice>
      <div className="flex flex-wrap gap-2.5">
        <button type="button" className={SECONDARY} onClick={cv.leave}>
          {t(locale, "onboarding", "profile.cv.pausedAction")}
        </button>
      </div>
    </div>
  );
}

function Step({ locale, cv }: Props): ReactElement {
  switch (cv.step) {
    case "consent":
      return <Consent locale={locale} cv={cv} />;
    case "choose":
    case "badfile":
      return <Choose locale={locale} cv={cv} />;
    case "reading":
      return <Reading locale={locale} cv={cv} />;
    case "done":
      return <Done locale={locale} cv={cv} />;
    case "failed":
      return <Failed locale={locale} cv={cv} />;
    case "paused":
      return <Paused locale={locale} cv={cv} />;
    case "loading":
      return (
        <p role="status" className="m-0 text-sm text-muted">
          {t(locale, "onboarding", "profile.cv.loading")}
        </p>
      );
  }
}

/**
 * A step that replaces another takes focus (the button that was pressed is gone), except the first one, which appears
 * under the option the person just picked and leaves focus there.
 */
function useFocusOnStep(step: CvStep) {
  const region = useRef<HTMLDivElement>(null);
  const previous = useRef<CvStep>("loading");
  useEffect(() => {
    if (previous.current !== "loading" && step !== "loading") focusClear(region.current);
    previous.current = step;
  }, [step]);
  return region;
}

export function OnboardingCvCard({ locale, cv }: Props): ReactElement {
  const region = useFocusOnStep(cv.step);
  return (
    <section
      aria-label={t(locale, "onboarding", "profile.cv.chooseHeading")}
      data-testid="onboarding-cv"
      className="box-border min-w-0 rounded-[18px] border border-accent bg-surface p-4 min-[641px]:p-6"
    >
      <div ref={region} tabIndex={-1} className="outline-none">
        <Step locale={locale} cv={cv} />
      </div>
    </section>
  );
}
