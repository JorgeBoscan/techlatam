import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

type ItemKey = "item1" | "item2" | "item3" | "item4";
const ITEM_KEYS: readonly ItemKey[] = ["item1", "item2", "item3", "item4"];

// A dynamic template-literal key can't satisfy the typed dictionary's
// literal key union (the established pattern — see theme-menu.tsx's
// LABEL_KEY), so each item's two keys is spelled out here.
const ITEMS = {
  item1: { question: "faq.items.item1.question", answer: "faq.items.item1.answer" },
  item2: { question: "faq.items.item2.question", answer: "faq.items.item2.answer" },
  item3: { question: "faq.items.item3.question", answer: "faq.items.item3.answer" },
  item4: { question: "faq.items.item4.question", answer: "faq.items.item4.answer" },
} as const;

export function LandingFaq({ locale }: { readonly locale: Locale }): React.ReactElement {
  return (
    <section id="faq" className="scroll-mt-20 bg-bg">
      <div className="mx-auto flex max-w-[820px] flex-col gap-5 px-5 py-14 sm:px-6 min-[820px]:py-[88px]">
        <h2 className="font-display text-[clamp(30px,6.5vw,42px)] leading-[1.1] font-bold tracking-tight text-text">
          {t(locale, "landing", "faq.heading")}
        </h2>
        {ITEM_KEYS.map((key) => (
          <FaqItem key={key} locale={locale} itemKey={key} />
        ))}
      </div>
    </section>
  );
}

function FaqItem({ locale, itemKey }: { readonly locale: Locale; readonly itemKey: ItemKey }): React.ReactElement {
  // eslint-disable-next-line security/detect-object-injection -- itemKey: ItemKey is a closed four-member union, never external input.
  const item = ITEMS[itemKey];
  return (
    <details className="border-b border-border py-4.5">
      {/* min-h-11: WP23's tail sweep measured this at 28px tall (below
          NFR-003's 44px floor) — min-h-7 was the pre-existing class.
          No `flex`/`items-center` here on purpose: `<summary>`'s native
          disclosure marker relies on its default `display: list-item`,
          which `display: flex` would silently remove. */}
      <summary className="min-h-11 cursor-pointer text-[17px] font-semibold text-text">
        {t(locale, "landing", item.question)}
      </summary>
      <p className="mt-2.5 text-[15px] leading-relaxed text-muted">{t(locale, "landing", item.answer)}</p>
    </details>
  );
}
