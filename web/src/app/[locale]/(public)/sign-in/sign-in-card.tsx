"use client";

import { useSearchParams } from "next/navigation";
import { Suspense, useEffect, useState } from "react";

import { QueryProvider } from "@/components/providers/query-provider";
import { SessionProvider, useAppSession } from "@/components/providers/session-provider";
import { t } from "@/i18n/dictionaries";
import { type Locale, localePath } from "@/i18n/locales";
import { isMockMode } from "@/lib/api-client";
import { dropReturnPath, peekReturnPath } from "@/lib/auth/after-logout";
import { readAuthConfig } from "@/lib/auth/config";
import { markSignedIn } from "@/lib/auth/landing";
import { startSignIn } from "@/lib/auth/start-sign-in";
import { sanitizeReturnPath } from "@/lib/return-path";

/**
 * By-reference links to the terms and privacy policy — same routes the
 * footer already links to (WP07's footer.tsx), built later by WP08;
 * see this WP's handover note, same pattern as the footer linking them
 * before WP08 existed.
 */
function ConsentText({ locale }: { readonly locale: Locale }): React.ReactElement {
  const root = localePath(locale);
  const template = t(locale, "account", "signIn.consent");
  const termsLabel = t(locale, "account", "signIn.termsLabel");
  const privacyLabel = t(locale, "account", "signIn.privacyLabel");
  const parts = template.split(/(\{terms\}|\{privacy\})/);

  return (
    <p className="text-xs leading-[1.6] text-muted">
      {parts.map((part, index) => {
        if (part === "{terms}") {
          return (
            <a key={index} href={`${root}/terms`} className="text-accent-text underline">
              {termsLabel}
            </a>
          );
        }
        if (part === "{privacy}") {
          return (
            <a key={index} href={`${root}/privacy`} className="text-accent-text underline">
              {privacyLabel}
            </a>
          );
        }
        return <span key={index}>{part}</span>;
      })}
    </p>
  );
}

const GOOGLE_BUTTON_CLASS =
  "flex min-h-12 items-center justify-center gap-2.5 rounded-[8px] border border-border bg-surface px-4 py-3 text-base leading-[22px] font-semibold text-text disabled:cursor-not-allowed disabled:opacity-60";

/**
 * The Google button's "G" (web/AGENTS.md "Third-party logos"): unchanged
 * from public/third-party/google/, the one folder check:colors skips.
 * `--color-google-surface` (colors.css) is fixed to the same light
 * value in both themes — a surface behind the mark, never a recolor of
 * it — so the mark stays legible in dark mode (T058 edge case).
 *
 * Review cycle 1, item 1: the backdrop belongs behind the mark, not the
 * whole button — `bg-google-surface` on the button put body text
 * (`text-text`) on a token fixed to the same light value in both themes,
 * 1.10:1 against dark mode's near-white text. The button itself stays on
 * `bg-surface` /
 * `text-text` (the design's `SignIn.dc.html`: `background: {{surface}}`),
 * which is AA in both themes by construction (every other `text-text`-on-
 * `bg-surface` pairing in this file already is); only the small wrapper
 * around `<img>` carries the fixed-light backdrop the mark needs.
 */
/**
 * What the Google button does: `link` goes straight to a page (mock mode, and the already-signed-in card);
 * `start` begins the real sign-in (a button, since it computes a challenge first), and is `disabled` when the
 * build has no sign-in service configured.
 */
type GoogleAction =
  | { readonly kind: "link"; readonly href: string; readonly signsIn?: boolean }
  | {
      readonly kind: "start";
      readonly onStart?: () => void;
      readonly disabled?: boolean;
      /** Clicked: the browser is on its way to the hosted sign-in. Off, and says "Redirecting…" (v0-27). */
      readonly redirecting?: boolean;
    };

function GoogleButton({
  locale,
  action,
}: {
  readonly locale: Locale;
  readonly action: GoogleAction;
}): React.ReactElement {
  const content = (
    <>
      <span className="flex items-center justify-center rounded-[4px] bg-google-surface p-0.5">
        {/* eslint-disable-next-line @next/next/no-img-element -- next/image's optimizer is disabled in this static export (next.config.ts: images.unoptimized) and this is Google's unaltered mark, not a candidate for optimization anyway. */}
        <img src="/third-party/google/google-g.svg" alt="" width={18} height={18} aria-hidden="true" />
      </span>
      {action.kind === "start" && action.redirecting
        ? t(locale, "account", "signIn.redirecting")
        : t(locale, "account", "signIn.continueWithGoogle")}
    </>
  );
  if (action.kind === "link") {
    return (
      // data-signs-in: this link marks the sign-in when followed (markSignedIn), which only the hydrated card's does; the
      // static fallback's link, followed before hydration, signs in without the mark, so a just-signed-in account with
      // unfinished onboarding is not sent to its step. Tests wait for it before clicking (e2e/helpers/sign-in.ts).
      <a
        href={action.href}
        onClick={action.signsIn ? markSignedIn : undefined}
        data-signs-in={action.signsIn ? "" : undefined}
        className={GOOGLE_BUTTON_CLASS}
      >
        {content}
      </a>
    );
  }
  return (
    // data-starts-sign-in: set only once the hydrated card's button has its handler; the static fallback's identical
    // button is inert (a click before hydration does nothing). Tests wait for it before clicking
    // (e2e/specs/sign-in.real.spec.ts).
    <button
      type="button"
      onClick={action.onStart}
      data-starts-sign-in={action.onStart ? "" : undefined}
      disabled={action.disabled}
      aria-busy={action.redirecting === true || undefined}
      className={GOOGLE_BUTTON_CLASS}
    >
      {content}
    </button>
  );
}

/**
 * A state the design has no render for (already signed in, sign-in unavailable, sign-in failed), drawn with the
 * design system's state colours: positive pill, warning, danger (design-system.md "States"). The words carry the
 * meaning; the colour only backs them.
 */
interface StatusNote {
  readonly text: string;
  readonly tone: "positive" | "warning" | "danger";
}

const STATUS_TONE_CLASS: Record<StatusNote["tone"], string> = {
  positive: "bg-accent-soft text-accent-text",
  warning: "bg-warning-soft text-warning",
  danger: "bg-danger-soft text-danger",
};

function SignInCardBody({
  locale,
  action,
  status,
}: {
  readonly locale: Locale;
  readonly action: GoogleAction;
  readonly status?: StatusNote;
}): React.ReactElement {
  // The page pads like the design's main (40 px, 24 px on phones, 24 / 16 px at the sides); this wrapper is the
  // design's own `padding: 40px 0`. The 641 px switch is the design's (`tl-only-d` / `tl-only-p`: 640 px and below
  // is the phone layout).
  return (
    <div className="flex w-full shrink-0 justify-center py-10">
      <div className="w-full max-w-[440px] rounded-[18px] border border-border bg-surface p-4 min-[641px]:p-8">
        <div className="flex flex-col items-stretch gap-4 text-center">
          <h1 className="font-display text-[28px] leading-[1.1] font-bold tracking-[-0.02em] text-text">
            {t(locale, "account", "signIn.heading")}
          </h1>
          <p className="text-sm leading-[1.6] text-muted">{t(locale, "account", "signIn.subtitle")}</p>
          {status !== undefined && (
            <p
              role="status"
              className={`rounded-[8px] px-3 py-2 text-sm font-medium ${STATUS_TONE_CLASS[status.tone]}`}
            >
              {status.text}
            </p>
          )}
          <GoogleButton locale={locale} action={action} />
          <ConsentText locale={locale} />
        </div>
      </div>
    </div>
  );
}

/**
 * Real mode (a build without the in-memory stand-in): the button starts the hosted sign-in. Without the sign-in
 * settings in the build, or if starting fails, it says so instead of leaving a dead or broken button.
 */
function RealSignInBody({
  locale,
  returnPath,
}: {
  readonly locale: Locale;
  readonly returnPath: string;
}): React.ReactElement {
  const config = readAuthConfig();
  const [failed, setFailed] = useState(false);
  // Off once clicked: the browser is leaving for the hosted UI, and a second start would race the first.
  const [redirecting, setRedirecting] = useState(false);
  const onStart = (): void => {
    if (config === undefined || redirecting) return;
    setRedirecting(true);
    dropReturnPath(); // one-shot: from here the pending sign-in carries the return path
    startSignIn(config, { returnPath, locale }).catch(() => {
      setRedirecting(false);
      setFailed(true);
    });
  };
  let status: StatusNote | undefined;
  if (config === undefined) status = { text: t(locale, "account", "signIn.unavailable"), tone: "warning" };
  else if (failed) status = { text: t(locale, "account", "signIn.failed"), tone: "danger" };
  const action: GoogleAction = { kind: "start", onStart, disabled: config === undefined || redirecting, redirecting };
  return <SignInCardBody locale={locale} action={action} {...(status !== undefined && { status })} />;
}

/**
 * The session-aware form (T058 edge case: a visitor already signed in
 * who opens sign-in is sent to Today rather than shown a dead button).
 * Inside a Suspense boundary (useSearchParams, same static-export
 * requirement as header-actions.tsx's LocaleMenu) — see SignInCard's
 * fallback for what a no-JS/pre-hydration visitor sees instead.
 */
function SignInForm({ locale }: { readonly locale: Locale }): React.ReactElement {
  const { session, isLoading } = useAppSession();
  const searchParams = useSearchParams();
  // No `?return=`: a refused session ends at the hosted logout, whose address cannot carry one, so the page waits in
  // sessionStorage until sign-in starts (`RealSignInBody`), which drops it. A pure read: the provider above remounts this
  // form once the session has been restored, so a read-and-remove here would lose it.
  const kept = peekReturnPath(locale);
  const asked = searchParams.get("return");
  const returnPath = asked === null && kept !== null ? kept : sanitizeReturnPath(asked, locale);
  const signedIn = !isLoading && session !== undefined;

  // Real mode: a signed-in visitor goes straight on, to the return path (Today by default), marked as a fresh sign-in so
  // an unfinished onboarding is resumed (SignInLanding). The mock always has a session, so there the card stays.
  useEffect(() => {
    if (!signedIn || isMockMode()) return;
    markSignedIn();
    dropReturnPath();
    window.location.replace(returnPath);
  }, [signedIn, returnPath]);

  if (signedIn) {
    return (
      <SignInCardBody
        locale={locale}
        action={{ kind: "link", href: returnPath, signsIn: true }}
        status={{ text: t(locale, "account", "signIn.alreadySignedIn"), tone: "positive" }}
      />
    );
  }
  if (!isMockMode()) {
    return <RealSignInBody locale={locale} returnPath={returnPath} />;
  }
  // Mock mode: following this link is the sign-in, so it marks it like the real callback does.
  return <SignInCardBody locale={locale} action={{ kind: "link", href: returnPath, signsIn: true }} />;
}

/**
 * The fallback rendered during static prerender and before the
 * `Suspense` boundary's content hydrates — a real, usable card, not
 * `null` (header-actions.tsx's LocaleFallbackLinks sets the precedent).
 * It cannot read `?return=` without `useSearchParams`, so in mock mode
 * the button targets Today directly; once JS hydrates, `SignInForm` takes
 * over with the real return path and the already-signed-in check. In real
 * mode it is the same button, inert until then (signing in needs scripts).
 */
function SignInFormFallback({ locale }: { readonly locale: Locale }): React.ReactElement {
  const action: GoogleAction = isMockMode() ? { kind: "link", href: `${localePath(locale)}/today` } : { kind: "start" };
  return <SignInCardBody locale={locale} action={action} />;
}

/**
 * Mock mode: clicking "Continue with Google" establishes a session through
 * WP06's stand-in (T058): the mock's `GET /v1/me` always has a seeded
 * session ready, so navigating into the `(app)` group is itself what
 * "signs in" here (research.md: mock session, real UI). Lands on Today.
 * Real mode: the button starts the hosted sign-in (authorization code with
 * PKCE) and `/auth/callback` finishes it.
 */
export function SignInCard({ locale }: { readonly locale: Locale }): React.ReactElement {
  return (
    <QueryProvider>
      <SessionProvider locale={locale} insideMain>
        <Suspense fallback={<SignInFormFallback locale={locale} />}>
          <SignInForm locale={locale} />
        </Suspense>
      </SessionProvider>
    </QueryProvider>
  );
}
