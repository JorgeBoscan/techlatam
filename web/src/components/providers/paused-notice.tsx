"use client";

import { usePathname } from "next/navigation";
import { type ReactElement, type ReactNode, useId, useLayoutEffect, useRef } from "react";

import { PAGE_PRIMARY_BUTTON } from "@/components/ui/button-classes";
import { t } from "@/i18n/dictionaries";
import { type Locale, localePath } from "@/i18n/locales";
import { useResumeAccount, useSession } from "@/lib/queries/me";

/**
 * Resume (F21, `POST /v1/me/resume`): the one way back for a paused account. Nothing resumes by itself and signing in
 * does not either (maintainer, 2026-12-18). A request in flight uses `aria-disabled`, like every page button.
 */
export function ResumeButton({
  locale,
  contextId,
}: {
  readonly locale: Locale;
  /**
   * The id of the sentence this button belongs to. With it the accessible name is "<label> <sentence>" (the label first,
   * so it still starts with what is on screen): the banner's Resume differs from the notice's or the card's (FR-001).
   */
  readonly contextId?: string;
}): ReactElement {
  const resume = useResumeAccount();
  const ownId = useId();
  return (
    <>
      <button
        type="button"
        id={ownId}
        aria-labelledby={contextId === undefined ? undefined : `${ownId} ${contextId}`}
        className={PAGE_PRIMARY_BUTTON}
        aria-disabled={resume.isPending || undefined}
        onClick={() => {
          if (!resume.isPending) resume.mutate();
        }}
      >
        {t(locale, "account", "paused.resume")}
      </button>
      {resume.isError && (
        <p role="alert" className="m-0 basis-full text-sm text-danger">
          {t(locale, "account", "paused.error")}
        </p>
      )}
    </>
  );
}

/**
 * The strip above every app page while the account is paused. No render draws it, so it is built from the design
 * system: the `warning-soft` fill and `warning` text of the admin "Paused" pill and the waitlist badge, and the page
 * primary button. Announced politely (`role="status"`).
 */
export function PausedBanner({ locale }: { readonly locale: Locale }): ReactElement {
  const sentenceId = useId();
  const ref = useRef<HTMLDivElement>(null);
  useStickyOffsets(ref);
  return (
    <div
      ref={ref}
      role="status"
      data-testid="paused-banner"
      className="sticky top-0 z-[60] box-border w-full bg-warning-soft text-warning"
    >
      <div className="mx-auto box-content flex max-w-[1200px] flex-wrap items-center gap-x-4 gap-y-2 px-4 py-3 min-[641px]:px-6">
        <p className="m-0 min-w-0 flex-1 basis-[260px] text-[14px] leading-[1.6]">
          <span id={sentenceId} className="font-semibold">
            {t(locale, "account", "paused.banner")}
          </span>{" "}
          {t(locale, "account", "paused.bannerBody")}
        </p>
        <ResumeButton locale={locale} contextId={sentenceId} />
      </div>
    </div>
  );
}

/**
 * The banner is pinned at the top and the sticky header sits right under it (maintainer's choice, 2026-12-18). The
 * header's `top` and the page's `scroll-padding-top` come from the banner's measured height in `--tl-banner-h`, so a
 * wrapped sentence (a phone, Portuguese) moves them too; `--tl-header-h` lets a focused control scroll clear of both.
 * Set from a measurement, never an inline script (CSP), and removed with the banner. Before paint, so nothing moves.
 */
function useStickyOffsets(banner: React.RefObject<HTMLElement | null>): void {
  useLayoutEffect(() => {
    const root = document.documentElement;
    let header: HTMLElement | null = null;
    let observer: ResizeObserver | undefined;
    // The header is read on every measurement: a layout swap or a re-mount replaces it, and the new one is watched.
    const measure = (): void => {
      const current = document.querySelector("header");
      if (current !== header) {
        if (header) observer?.unobserve(header);
        if (current) observer?.observe(current);
        header = current;
      }
      root.style.setProperty("--tl-banner-h", `${String(banner.current?.offsetHeight ?? 0)}px`);
      root.style.setProperty("--tl-header-h", `${String(header?.offsetHeight ?? 0)}px`);
    };
    if (typeof ResizeObserver !== "undefined") {
      observer = new ResizeObserver(measure);
      if (banner.current) observer.observe(banner.current);
    }
    measure();
    return () => {
      observer?.disconnect();
      root.style.removeProperty("--tl-banner-h");
      root.style.removeProperty("--tl-header-h");
    };
  }, [banner]);
}

/** Waitlist.dc.html spacing, as the waitlist and suspended notices use it: 64 px above the card on a phone, 80 px wide. */
const NOTICE_SPACING = "px-4 py-16 min-[641px]:px-6 min-[641px]:py-20";

/** The paused state is a warning, not a failure: the word and the icon go with the warning colors. */
function PausedBadge({ label }: { readonly label: string }): ReactElement {
  return (
    <span className="inline-flex items-center gap-1.5 self-center rounded-full bg-warning-soft px-2.5 py-1 text-xs leading-[normal] font-semibold text-warning">
      <svg aria-hidden="true" viewBox="0 0 16 16" className="size-3.5 fill-none stroke-current" strokeWidth="1.5">
        <circle cx="8" cy="8" r="6.25" />
        <path d="M6.25 5.5v5M9.75 5.5v5" strokeLinecap="round" />
      </svg>
      {label}
    </span>
  );
}

/**
 * What a paused account sees in place of a page the server refuses it (403 `account_inactive`): the same words as the
 * banner, Resume, and a way to the Privacy center, whose data rights keep working. Modelled on the waitlist notice.
 */
export function PausedNotice({ locale }: { readonly locale: Locale }): ReactElement {
  return (
    <div data-testid="paused-notice" className={`flex justify-center ${NOTICE_SPACING}`}>
      <div className="flex w-full max-w-[520px] flex-col gap-4 rounded-[18px] border border-border bg-surface p-4 text-center min-[641px]:p-8">
        <PausedBadge label={t(locale, "account", "paused.badge")} />
        <h1 className="font-display text-[30px] leading-[1.1] font-bold tracking-[-0.02em]">
          {t(locale, "account", "paused.heading")}
        </h1>
        <p className="text-[15px] leading-[1.6] text-muted">{t(locale, "account", "paused.bannerBody")}</p>
        <div className="flex flex-wrap items-center justify-center gap-3">
          <ResumeButton locale={locale} />
        </div>
        <p className="text-sm leading-[1.6] text-muted">
          {t(locale, "account", "paused.rights")}{" "}
          <a href={`${localePath(locale)}/privacy-center`} className="text-accent-text underline">
            {t(locale, "account", "paused.rightsLink")}
          </a>
        </p>
      </div>
    </div>
  );
}

/** The pages a paused account may still use: Settings and the Privacy center (their reads are on the allowlist). */
function pausedCanUse(pathname: string, locale: Locale): boolean {
  const root = localePath(locale);
  return [`${root}/settings`, `${root}/privacy-center`].some(
    (page) => pathname === page || pathname.startsWith(`${page}/`),
  );
}

/** Wraps the page inside the shell: a paused account sees the notice on every page but Settings and the Privacy center. */
export function PausedGate({ locale, children }: { readonly locale: Locale; readonly children: ReactNode }): ReactNode {
  const paused = useSession().data?.status === "paused";
  const pathname = usePathname();
  return paused && !pausedCanUse(pathname, locale) ? <PausedNotice locale={locale} /> : children;
}
