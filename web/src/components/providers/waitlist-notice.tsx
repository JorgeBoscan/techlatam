import { PublicFooter } from "@/components/public/footer";
import { PublicHeader } from "@/components/public/header";
import { t } from "@/i18n/dictionaries";
import { type Locale, localePath } from "@/i18n/locales";

const BUTTON_CLASS =
  "inline-flex min-h-11 items-center justify-center rounded-[8px] border border-border bg-surface px-3.5 py-2 text-sm font-semibold whitespace-nowrap text-text";

/** The waitlist state is a warning, not a success: the word and the icon go with the warning colors. */
function WaitlistBadge({ label }: { readonly label: string }): React.ReactElement {
  return (
    <span className="inline-flex items-center gap-1.5 rounded-full bg-warning-soft px-2.5 py-1 text-xs font-semibold text-warning">
      <svg aria-hidden="true" viewBox="0 0 16 16" className="size-3.5 fill-none stroke-current" strokeWidth="1.5">
        <circle cx="8" cy="8" r="6.25" />
        <path d="M8 4.5V8l2.25 1.5" strokeLinecap="round" />
      </svg>
      {label}
    </span>
  );
}

// Waitlist.dc.html: main padding 40 px 24 px (24 px 16 px on phones) plus a 40 px wrapper, so 80 px above the card on
// desktop and 64 px on phones. Inside the sign-in page the page itself already supplies 40 px and 20 px sides. The
// 641 px switch is the design's own (640 px and below is the phone layout).
const OWN_MAIN_SPACING = "px-4 py-16 min-[641px]:px-6 min-[641px]:py-20";
// -mx-1: the sign-in page pads phones 20 px a side where the design has 16 px (see sign-in-card.tsx).
const INSIDE_MAIN_SPACING = "-mx-1 px-0 py-6 min-[641px]:mx-0 min-[641px]:py-10";

function WaitlistCard({
  locale,
  email,
  onSignOut,
  spacing,
}: {
  readonly locale: Locale;
  readonly email: string;
  readonly onSignOut: () => void;
  readonly spacing: string;
}): React.ReactElement {
  return (
    <div className={`flex justify-center ${spacing}`}>
      <div className="flex w-full max-w-[520px] flex-col gap-4 rounded-[18px] border border-border bg-surface p-4 text-center min-[641px]:p-8">
        <WaitlistBadge label={t(locale, "account", "waitlist.badge")} />
        <h1 className="font-display text-[30px] leading-[1.1] font-bold tracking-[-0.02em]">
          {t(locale, "account", "waitlist.heading")}
        </h1>
        <p className="text-[15px] leading-[1.6] text-muted">{t(locale, "account", "waitlist.body", { email })}</p>
        <p className="text-sm leading-[1.6] text-muted">{t(locale, "account", "waitlist.meanwhile")}</p>
        <div className="flex flex-wrap justify-center gap-3">
          <a href={`${localePath(locale)}/countries`} className={BUTTON_CLASS}>
            {t(locale, "account", "waitlist.countries")}
          </a>
          <a href={`${localePath(locale)}/sources`} className={BUTTON_CLASS}>
            {t(locale, "account", "waitlist.sources")}
          </a>
        </div>
        <button type="button" onClick={onSignOut} className={BUTTON_CLASS}>
          {t(locale, "account", "waitlist.signOut")}
        </button>
      </div>
    </div>
  );
}

/**
 * What a waitlisted account sees instead of the app (F1's user cap; docs/design/pages/Waitlist.dc.html). The server
 * already refuses every other route for it; this only explains why. The email is the person's own, shown in their
 * browser and nowhere else. The queue position in the design is left out: the API does not return one. The mock's
 * header is the public one; a signed-in person still needs a way out, so the card keeps a sign-out button.
 */
export function WaitlistNotice({
  locale,
  email,
  onSignOut,
  insideMain,
}: {
  readonly locale: Locale;
  readonly email: string;
  readonly onSignOut: () => void;
  /** True on the sign-in page, where the public header, `<main>` and footer already surround the provider. */
  readonly insideMain: boolean;
}): React.ReactElement {
  const card = (
    <WaitlistCard
      locale={locale}
      email={email}
      onSignOut={onSignOut}
      spacing={insideMain ? INSIDE_MAIN_SPACING : OWN_MAIN_SPACING}
    />
  );
  if (insideMain) return card;
  return (
    <div className="flex min-h-screen flex-col bg-bg text-text">
      <PublicHeader locale={locale} />
      <main id="main-content" className="flex-1">
        {card}
      </main>
      <PublicFooter locale={locale} />
    </div>
  );
}
