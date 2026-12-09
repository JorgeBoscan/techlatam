import { isSupportedLocale, type Locale } from "@/i18n/locales";

// What the callback needs from the tab that started sign-in. In sessionStorage (this tab only, gone when it closes),
// and only between the redirect and the callback: the callback deletes it whatever the outcome.
const KEY = "techlatam.pending_sign_in";

export interface PendingSignIn {
  readonly verifier: string;
  readonly state: string;
  readonly returnPath: string;
  readonly locale: Locale;
  /** When sign-in started (ms since the epoch), so a second start soon after reuses this entry. */
  readonly startedAt?: number;
}

export function savePending(pending: PendingSignIn): void {
  sessionStorage.setItem(KEY, JSON.stringify(pending));
}

/** `undefined` when nothing is stored or what is stored is not the expected shape. */
export function readPending(): PendingSignIn | undefined {
  const raw = sessionStorage.getItem(KEY);
  if (raw === null) return undefined;
  try {
    const value = JSON.parse(raw) as Partial<Record<keyof PendingSignIn, unknown>>;
    const { verifier, state, returnPath, locale, startedAt } = value;
    if (
      typeof verifier === "string" &&
      typeof state === "string" &&
      typeof returnPath === "string" &&
      typeof locale === "string" &&
      isSupportedLocale(locale)
    ) {
      return { verifier, state, returnPath, locale, ...(typeof startedAt === "number" && { startedAt }) };
    }
  } catch {
    // Not JSON: treated as nothing stored.
  }
  return undefined;
}

export function clearPending(): void {
  sessionStorage.removeItem(KEY);
}
