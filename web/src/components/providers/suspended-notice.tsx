import { PublicFooter } from "@/components/public/footer";
import { PublicHeader } from "@/components/public/header";
import { t } from "@/i18n/dictionaries";
import { type Locale, localePath } from "@/i18n/locales";

// Same address as the footer's Support and Remove-my-company links (web/content/legal/*.md).
const SUPPORT_EMAIL = "hola@techlatam.dev";

const BUTTON_CLASS =
  "inline-flex min-h-11 items-center justify-center rounded-[8px] border border-border bg-surface px-3.5 py-2 text-sm font-semibold whitespace-nowrap text-text focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent-text";

// Waitlist.dc.html spacing, as the waitlist notice uses it: 80 px above the card on desktop and 64 px on a phone; inside the
// sign-in page the page supplies the main padding, so only the 40 px wrapper is left.
const OWN_MAIN_SPACING = "px-4 py-16 min-[641px]:px-6 min-[641px]:py-20";
const INSIDE_MAIN_SPACING = "px-0 py-10";

/** A refusal, not a wait: the badge takes the danger tokens (the waitlist's takes the warning ones). */
function SuspendedBadge({ label }: { readonly label: string }): React.ReactElement {
  return (
    <span className="inline-flex items-center gap-1.5 self-center rounded-full bg-danger-soft px-2.5 py-1 text-xs leading-[normal] font-semibold text-danger">
      <svg aria-hidden="true" viewBox="0 0 16 16" className="size-3.5 fill-none stroke-current" strokeWidth="1.5">
        <circle cx="8" cy="8" r="6.25" />
        <path d="M3.6 12.4l8.8-8.8" strokeLinecap="round" />
      </svg>
      {label}
    </span>
  );
}

function SuspendedCard({ locale, spacing }: { readonly locale: Locale; readonly spacing: string }): React.ReactElement {
  return (
    <div className={`flex justify-center ${spacing}`}>
      <div className="flex w-full max-w-[520px] flex-col gap-4 rounded-[18px] border border-border bg-surface p-4 text-center min-[641px]:p-8">
        <SuspendedBadge label={t(locale, "common", "suspended.badge")} />
        <h1 className="font-display text-[30px] leading-[1.1] font-bold tracking-[-0.02em]">
          {t(locale, "common", "suspended.heading")}
        </h1>
        <p className="text-[15px] leading-[1.6] text-muted">{t(locale, "common", "suspended.body")}</p>
        <p className="text-sm leading-[1.6] text-muted">
          {t(locale, "common", "suspended.support")}{" "}
          <a href={`mailto:${SUPPORT_EMAIL}`} className="text-accent-text underline">
            {SUPPORT_EMAIL}
          </a>
        </p>
        <div className="flex justify-center">
          <a href={localePath(locale)} className={BUTTON_CLASS}>
            {t(locale, "common", "suspended.home")}
          </a>
        </div>
      </div>
    </div>
  );
}

/**
 * What a banned account sees instead of the app (v0-25; modelled on the waitlist notice). The server already refuses
 * every route for it with 403 `account_suspended`; this only explains why. It shows nothing from the account, not even
 * the email, and the browser's own session has been cleared by the provider before this renders.
 */
export function SuspendedNotice({
  locale,
  insideMain,
}: {
  readonly locale: Locale;
  /** True on the sign-in page, where the public header, `<main>` and footer already surround the provider. */
  readonly insideMain: boolean;
}): React.ReactElement {
  if (insideMain) return <SuspendedCard locale={locale} spacing={INSIDE_MAIN_SPACING} />;
  return (
    <div className="flex min-h-screen flex-col bg-bg text-text">
      <PublicHeader locale={locale} />
      <main id="main-content" className="flex-1">
        <SuspendedCard locale={locale} spacing={OWN_MAIN_SPACING} />
      </main>
      <PublicFooter locale={locale} />
    </div>
  );
}
