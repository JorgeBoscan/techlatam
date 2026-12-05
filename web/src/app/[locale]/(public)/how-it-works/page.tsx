import type { Metadata } from "next";

import { SessionLink } from "@/components/public/session-link";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { assertSupportedLocale, localePath } from "@/i18n/locales";
import { pageMetadata } from "@/lib/seo/metadata";

import {
  BUTTON_PRIMARY,
  BUTTON_SECONDARY,
  CARD_CLASS,
  CARD_HEADING_CLASS,
  PageMain,
  PageTitleBlock,
} from "../content-page";

/**
 * How it works (T037, FR-010), from PRD §1, §3 and F8. There is no
 * design file for this page (`docs/design/pages/` has none) — it is
 * built from `design-system.md` and the landing page's own section
 * patterns (`components/public/landing-how-it-works.tsx`'s card grid,
 * `content-page.tsx`'s shared header), so this page and the landing
 * page read as one site rather than two visual languages, as this WP's
 * handover note records.
 *
 * This is a full standalone page, not a duplicate of the landing page's
 * `#how` teaser section: the landing section is three steps and a
 * sentence each; this one is the five steps PRD §3 actually describes,
 * plus the "what we never do" guarantees and the onward links to
 * Sources and FAQ that the landing teaser has no room for. The header's
 * nav item labelled "How it works" still targets the landing page's
 * anchor (`header-nav.tsx`'s `navItems`, WP07's decision, not this WP's
 * file to change) — this page is reached from that teaser's own
 * "keep reading" link and by direct URL, which is what objective 6
 * ("every header and footer link resolves") needs: no header or footer
 * link anywhere in the shell points at this route, so none was broken
 * before it existed, and none needed to change for it to exist either.
 */
export async function generateMetadata({ params }: { params: Promise<{ locale: string }> }): Promise<Metadata> {
  const locale = assertSupportedLocale((await params).locale);
  return pageMetadata({
    locale,
    title: t(locale, "content", "howItWorks.title"),
    description: t(locale, "content", "howItWorks.description"),
    pathSuffix: "/how-it-works",
  });
}

type StepKey = "sources" | "eligibility" | "ranking" | "assistant" | "apply";

// Each step's two keys spelled out, not built from a template literal:
// the established pattern (see landing-how-it-works.tsx's STEPS and
// theme-menu.tsx's LABEL_KEY) — a dynamic template-literal key can't
// satisfy the typed dictionary's literal key union two segments deep.
const STEPS = {
  sources: { title: "howItWorks.steps.sources.title", body: "howItWorks.steps.sources.body" },
  eligibility: { title: "howItWorks.steps.eligibility.title", body: "howItWorks.steps.eligibility.body" },
  ranking: { title: "howItWorks.steps.ranking.title", body: "howItWorks.steps.ranking.body" },
  assistant: { title: "howItWorks.steps.assistant.title", body: "howItWorks.steps.assistant.body" },
  apply: { title: "howItWorks.steps.apply.title", body: "howItWorks.steps.apply.body" },
} as const;
const STEP_KEYS: readonly StepKey[] = ["sources", "eligibility", "ranking", "assistant", "apply"];

const GUARANTEE_KEYS = [
  "howItWorks.guarantees.noCv",
  "howItWorks.guarantees.noContact",
  "howItWorks.guarantees.noTrackers",
  "howItWorks.guarantees.noAutoApply",
] as const;

function StepCard({ locale, stepKey }: { readonly locale: Locale; readonly stepKey: StepKey }): React.ReactElement {
  // eslint-disable-next-line security/detect-object-injection -- stepKey: StepKey is a closed five-member union, never external input.
  const step = STEPS[stepKey];
  return (
    <div className={`${CARD_CLASS} gap-2`}>
      <h2 className={CARD_HEADING_CLASS}>{t(locale, "content", step.title)}</h2>
      <p className="m-0 text-[15px] leading-[1.6] text-muted">{t(locale, "content", step.body)}</p>
    </div>
  );
}

function Guarantees({ locale }: { readonly locale: Locale }): React.ReactElement {
  return (
    <section className={`${CARD_CLASS} flex-[1_1_280px] gap-2`}>
      <h2 className={CARD_HEADING_CLASS}>{t(locale, "content", "howItWorks.guarantees.heading")}</h2>
      <ul className="m-0 flex list-disc flex-col gap-2 pl-5 text-[15px] leading-[1.6] text-muted">
        {GUARANTEE_KEYS.map((key) => (
          <li key={key}>{t(locale, "content", key)}</li>
        ))}
      </ul>
    </section>
  );
}

function KeepReading({ locale }: { readonly locale: Locale }): React.ReactElement {
  const root = localePath(locale);
  return (
    <section className={`${CARD_CLASS} flex-[1_1_280px] gap-2`}>
      <h2 className={CARD_HEADING_CLASS}>{t(locale, "content", "howItWorks.more.heading")}</h2>
      {/* inline-flex min-h-11 items-center on both links below: WP23's
          tail sweep measured these at ~23px tall (below NFR-003's 44px
          floor). */}
      <nav aria-label={t(locale, "content", "howItWorks.more.heading")} className="flex flex-col text-[15px]">
        <a
          href={`${root}/sources`}
          className="inline-flex min-h-11 items-center font-semibold text-accent-text hover:underline"
        >
          {t(locale, "content", "howItWorks.more.sources")}
        </a>
        <a
          href={`${root}/faq`}
          className="inline-flex min-h-11 items-center font-semibold text-accent-text hover:underline"
        >
          {t(locale, "content", "howItWorks.more.faq")}
        </a>
      </nav>
    </section>
  );
}

export default async function HowItWorksPage({
  params,
}: Readonly<{ params: Promise<{ locale: string }> }>): Promise<React.ReactElement> {
  const locale = assertSupportedLocale((await params).locale);
  const root = localePath(locale);
  return (
    <PageMain>
      <PageTitleBlock
        eyebrow={t(locale, "content", "howItWorks.eyebrow")}
        heading={t(locale, "content", "howItWorks.heading")}
        intro={t(locale, "content", "howItWorks.intro")}
      />
      <div className="grid gap-4 [grid-template-columns:repeat(auto-fit,minmax(260px,1fr))]">
        {STEP_KEYS.map((key) => (
          <StepCard key={key} locale={locale} stepKey={key} />
        ))}
      </div>
      <div className="flex flex-wrap gap-4">
        <Guarantees locale={locale} />
        <KeepReading locale={locale} />
      </div>
      {/* "The same two calls to action as the landing page" (T037 step 3), as the design system's two buttons. */}
      <div className="flex flex-wrap gap-3">
        <SessionLink
          locale={locale}
          className={BUTTON_PRIMARY}
          labels={{
            signedOut: t(locale, "content", "howItWorks.ctaSignIn"),
            signedIn: t(locale, "content", "howItWorks.ctaToday"),
          }}
        />
        {/* /connect is the Connect your AI page; /connect-ai had no page behind it. */}
        <a href={`${root}/connect`} className={BUTTON_SECONDARY}>
          {t(locale, "content", "howItWorks.ctaConnectAi")}
        </a>
      </div>
    </PageMain>
  );
}
