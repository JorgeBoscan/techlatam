import { Breadcrumbs } from "@/components/public/breadcrumbs";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { localePath } from "@/i18n/locales";

/**
 * The page head and card shell shared by WP08's content pages
 * (how-it-works, FAQ, Sources). There is no design file for How it
 * works or FAQ, so all three reuse the landing page's established
 * section patterns — the same `max-w-[1200px]` measure, the same
 * `min-[820px]` breakpoint and the same card as
 * `components/public/landing-how-it-works.tsx` — rather than inventing
 * a second visual language for the same site.
 *
 * It lives here, next to its only three callers, rather than in
 * `components/public/`: that directory's files are WP07's and WP21's
 * owned surface.
 */

/** Same card as the landing page's step and why cards. */
export const CARD_CLASS = "flex flex-col gap-3 rounded-[18px] border border-border bg-surface p-7";

export function ContentPageHeader({
  locale,
  trailLabel,
  eyebrow,
  heading,
  intro,
}: {
  readonly locale: Locale;
  readonly trailLabel: string;
  readonly eyebrow?: string;
  readonly heading: string;
  readonly intro: string;
}): React.ReactElement {
  return (
    <>
      <Breadcrumbs
        locale={locale}
        trail={[{ label: t(locale, "nav", "breadcrumbs.root"), href: localePath(locale) }, { label: trailLabel }]}
      />
      <div className="mx-auto flex max-w-[820px] flex-col gap-3.5 px-5 pt-6 pb-10 sm:px-6">
        {eyebrow !== undefined && (
          <span className="text-[13px] font-bold uppercase tracking-[0.08em] text-accent-text">{eyebrow}</span>
        )}
        <h1 className="font-display text-[clamp(30px,6.5vw,42px)] leading-[1.1] font-bold tracking-tight text-text">
          {heading}
        </h1>
        <p className="text-[17px] leading-relaxed text-muted">{intro}</p>
      </div>
    </>
  );
}
