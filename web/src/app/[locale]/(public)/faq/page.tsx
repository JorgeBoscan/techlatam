import type { Metadata } from "next";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { assertSupportedLocale, localePath } from "@/i18n/locales";
import { pageMetadata } from "@/lib/seo/metadata";

import { ContentPageHeader } from "../content-page";

/**
 * FAQ (T038, FR-010). No design file; follows the landing page's
 * disclosure pattern (`components/public/landing-faq.tsx`) — `details`/
 * `summary`, the native element that needs no script to be reachable
 * with JavaScript disabled (NFR-010) and announces its own expanded
 * state to a screen reader without any ARIA this page would have to
 * maintain by hand.
 *
 * Every answer traces to a product doc, recorded here rather than only
 * in the handover note since the claim and its source are easiest to
 * check side by side:
 *   - free: PRD §4/§11 (no payments anywhere in the service).
 *   - data: quotes `web/content/legal/privacy.en.md`'s "What we never
 *     do" section verbatim ("We never store your CV file, its full text
 *     or your contact details.") rather than paraphrasing it, per this
 *     WP's edge case ("a privacy answer that contradicts the privacy
 *     policy is worse than no answer").
 *   - countries: F5, the eligibility model (remote worldwide + region).
 *   - sources: PRD §8 (company job boards and permitting job boards).
 *   - ranking: F7 (deterministic, published rules, same result every
 *     time).
 *   - apply: F13 (assisted only; never automatic).
 *   - assistant: the MCP-first design (ARCHITECTURE §1) — the website
 *     works standalone; MCP is optional.
 *   - delete: F21, "Delete my account" is in v0 and self-service from
 *     Settings (PRD §21/line 340: the full Privacy center is out of
 *     v0's scope, but "Download my data" and "Delete my account" are
 *     in it, from the one v0 Settings page).
 */
export async function generateMetadata({ params }: { params: Promise<{ locale: string }> }): Promise<Metadata> {
  const locale = assertSupportedLocale((await params).locale);
  return pageMetadata({
    locale,
    title: t(locale, "content", "faq.title"),
    description: t(locale, "content", "faq.description"),
    pathSuffix: "/faq",
  });
}

type ItemKey = "free" | "data" | "countries" | "sources" | "ranking" | "apply" | "assistant" | "delete";

// Each item's two keys spelled out, not built from a template literal —
// the established pattern; see how-it-works/page.tsx's STEPS.
const ITEMS = {
  free: { question: "faq.items.free.question", answer: "faq.items.free.answer" },
  data: { question: "faq.items.data.question", answer: "faq.items.data.answer" },
  countries: { question: "faq.items.countries.question", answer: "faq.items.countries.answer" },
  sources: { question: "faq.items.sources.question", answer: "faq.items.sources.answer" },
  ranking: { question: "faq.items.ranking.question", answer: "faq.items.ranking.answer" },
  apply: { question: "faq.items.apply.question", answer: "faq.items.apply.answer" },
  assistant: { question: "faq.items.assistant.question", answer: "faq.items.assistant.answer" },
  delete: { question: "faq.items.delete.question", answer: "faq.items.delete.answer" },
} as const;
const ITEM_KEYS: readonly ItemKey[] = [
  "free",
  "data",
  "countries",
  "sources",
  "ranking",
  "apply",
  "assistant",
  "delete",
];

function FaqItem({ locale, itemKey }: { readonly locale: Locale; readonly itemKey: ItemKey }): React.ReactElement {
  // eslint-disable-next-line security/detect-object-injection -- itemKey: ItemKey is a closed eight-member union, never external input.
  const item = ITEMS[itemKey];
  return (
    <details className="rounded-[14px] border border-border bg-surface px-5 py-4">
      {/* min-h-11: WP23's tail sweep measured this at 28px tall (below
          NFR-003's 44px floor) — min-h-7 was the pre-existing class;
          same finding and fix as landing-faq.tsx's own FaqItem. No
          `flex` here on purpose: `<summary>`'s native disclosure marker
          relies on its default `display: list-item`. */}
      <summary className="min-h-11 cursor-pointer text-[17px] font-semibold text-text">
        {t(locale, "content", item.question)}
      </summary>
      <p className="mt-2.5 text-[15px] leading-relaxed text-muted">
        {t(locale, "content", item.answer)}
        {itemKey === "delete" && (
          <>
            {" "}
            <a href={`${localePath(locale)}/settings`} className="font-semibold text-accent-text hover:underline">
              {t(locale, "content", "faq.links.settings")}
            </a>
          </>
        )}
      </p>
    </details>
  );
}

export default async function FaqPage({
  params,
}: Readonly<{ params: Promise<{ locale: string }> }>): Promise<React.ReactElement> {
  const locale = assertSupportedLocale((await params).locale);
  return (
    <>
      <ContentPageHeader
        locale={locale}
        trailLabel={t(locale, "nav", "header.faq")}
        heading={t(locale, "content", "faq.heading")}
        intro={t(locale, "content", "faq.intro")}
      />
      <div className="mx-auto flex max-w-[820px] flex-col gap-3 px-5 pb-14 sm:px-6 min-[820px]:pb-[88px]">
        {ITEM_KEYS.map((key) => (
          <FaqItem key={key} locale={locale} itemKey={key} />
        ))}
      </div>
    </>
  );
}
