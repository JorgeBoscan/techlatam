"use client";

import { useSearchParams } from "next/navigation";
import { Suspense } from "react";

import { QueryProvider } from "@/components/providers/query-provider";
import { SessionProvider, useAppSession } from "@/components/providers/session-provider";
import { t } from "@/i18n/dictionaries";
import { type Locale, localePath } from "@/i18n/locales";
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
    <p className="text-xs leading-relaxed text-muted">
      {parts.map((part, index) => {
        if (part === "{terms}") {
          return (
            <a key={index} href={`${root}/terms`} className="underline">
              {termsLabel}
            </a>
          );
        }
        if (part === "{privacy}") {
          return (
            <a key={index} href={`${root}/privacy`} className="underline">
              {privacyLabel}
            </a>
          );
        }
        return <span key={index}>{part}</span>;
      })}
    </p>
  );
}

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
function GoogleButton({ locale, href }: { readonly locale: Locale; readonly href: string }): React.ReactElement {
  return (
    <a
      href={href}
      className="flex min-h-12 items-center justify-center gap-2.5 rounded-[8px] border border-border bg-surface px-4 py-3 text-sm font-semibold text-text"
    >
      <span className="flex items-center justify-center rounded-[4px] bg-google-surface p-0.5">
        {/* eslint-disable-next-line @next/next/no-img-element -- next/image's optimizer is disabled in this static export (next.config.ts: images.unoptimized) and this is Google's unaltered mark, not a candidate for optimization anyway. */}
        <img src="/third-party/google/google-g.svg" alt="" width={18} height={18} aria-hidden="true" />
      </span>
      {t(locale, "account", "signIn.continueWithGoogle")}
    </a>
  );
}

function SignInCardBody({
  locale,
  googleHref,
  statusNote,
}: {
  readonly locale: Locale;
  readonly googleHref: string;
  readonly statusNote?: string;
}): React.ReactElement {
  return (
    <div className="w-full max-w-[440px] rounded-[18px] border border-border bg-surface p-8">
      <div className="flex flex-col items-stretch gap-4 text-center">
        <h1 className="font-display text-[28px] leading-tight font-bold tracking-tight text-text">
          {t(locale, "account", "signIn.heading")}
        </h1>
        <p className="text-sm leading-relaxed text-muted">{t(locale, "account", "signIn.subtitle")}</p>
        {statusNote !== undefined && <p className="text-sm font-medium text-accent-text">{statusNote}</p>}
        <GoogleButton locale={locale} href={googleHref} />
        <ConsentText locale={locale} />
      </div>
    </div>
  );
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
  const returnPath = sanitizeReturnPath(searchParams.get("return"), locale);

  if (!isLoading && session) {
    return (
      <SignInCardBody
        locale={locale}
        googleHref={returnPath}
        statusNote={t(locale, "account", "signIn.alreadySignedIn")}
      />
    );
  }

  return <SignInCardBody locale={locale} googleHref={returnPath} />;
}

/**
 * The fallback rendered during static prerender and before the
 * `Suspense` boundary's content hydrates — a real, usable card, not
 * `null` (header-actions.tsx's LocaleFallbackLinks sets the precedent).
 * It cannot read `?return=` without `useSearchParams`, so the button
 * targets Today directly; once JS hydrates, `SignInForm` takes over
 * with the real return path and the already-signed-in check.
 */
function SignInFormFallback({ locale }: { readonly locale: Locale }): React.ReactElement {
  return <SignInCardBody locale={locale} googleHref={`${localePath(locale)}/today`} />;
}

/**
 * Clicking "Continue with Google" establishes a session through WP06's
 * stand-in (T058): the mock's `GET /v1/me` always has a seeded session
 * ready, so navigating into the `(app)` group is itself what
 * "signs in" here — there is no separate login call in the contract
 * (research.md: mock session, real UI). Lands on Today; WP13's
 * onboarding will replace this once it exists (seam noted in this WP's
 * handover).
 */
export function SignInCard({ locale }: { readonly locale: Locale }): React.ReactElement {
  return (
    <QueryProvider>
      <SessionProvider locale={locale}>
        <Suspense fallback={<SignInFormFallback locale={locale} />}>
          <SignInForm locale={locale} />
        </Suspense>
      </SessionProvider>
    </QueryProvider>
  );
}
