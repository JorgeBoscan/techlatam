"use client";

import { useEffect, useRef, useState } from "react";

import { t } from "@/i18n/dictionaries";
import { DEFAULT_LOCALE, type Locale, localePath } from "@/i18n/locales";
import { completeSignIn } from "@/lib/auth/complete-sign-in";
import { readPending } from "@/lib/auth/pending";

/**
 * Finishes sign-in (authorization code + PKCE). It reads the one-time code and state from the address, removes them
 * from it at once, and either goes on to the saved return path or says sign-in didn't finish.
 */
export function CallbackView(): React.ReactElement {
  // The language saved when sign-in started: known before the exchange, so "signing you in" is already in it.
  const [locale, setLocale] = useState<Locale>(DEFAULT_LOCALE);
  // Why sign-in failed: a short fixed reason code (never a code, state or verifier), shown so a failure can be traced.
  const [failure, setFailure] = useState<string | undefined>(undefined);
  // The effect runs twice under React Strict Mode in development; the code can only be used once.
  const started = useRef(false);

  useEffect(() => {
    if (started.current) return;
    started.current = true;
    const query = new URLSearchParams(window.location.search);
    setLocale(readPending()?.locale ?? DEFAULT_LOCALE);
    window.history.replaceState(null, "", window.location.pathname);
    void completeSignIn(query).then((outcome) => {
      if (outcome.ok) {
        window.location.replace(outcome.returnPath);
      } else {
        setFailure(outcome.reason);
      }
    });
  }, []);

  return (
    <main
      lang={locale}
      className="flex min-h-screen flex-col items-center justify-center gap-4 bg-bg p-8 text-center text-text"
    >
      {failure === undefined ? (
        <p role="status" className="text-muted">
          {t(locale, "account", "callback.signingIn")}
        </p>
      ) : (
        <>
          <h1 className="font-display text-2xl font-bold">{t(locale, "account", "callback.errorHeading")}</h1>
          <p className="max-w-[440px] text-muted">{t(locale, "account", "callback.errorBody")}</p>
          <a
            href={`${localePath(locale)}/sign-in`}
            className="flex min-h-12 items-center justify-center rounded-[8px] border border-border bg-surface px-4 py-3 text-sm font-semibold text-text"
          >
            {t(locale, "account", "callback.tryAgain")}
          </a>
          <p className="text-sm text-muted">{t(locale, "account", "callback.reason", { code: failure })}</p>
        </>
      )}
    </main>
  );
}
