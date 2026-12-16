import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import { reveal, staggerDelay } from "./reveal";
import { H2_CLASS } from "./section-heading";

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
    <section id="faq" className="scroll-mt-[84px] border-y border-border bg-panel">
      <div className="mx-auto box-content flex max-w-[820px] flex-col gap-5 px-6 py-14 min-[821px]:py-[88px]">
        <h2 {...reveal("right", 0)} className={H2_CLASS}>
          {t(locale, "landing", "faq.heading")}
        </h2>
        {ITEM_KEYS.map((key, i) => (
          <FaqItem key={key} locale={locale} itemKey={key} index={i} />
        ))}
      </div>
    </section>
  );
}

function FaqItem({
  locale,
  itemKey,
  index,
}: {
  readonly locale: Locale;
  readonly itemKey: ItemKey;
  readonly index: number;
}): React.ReactElement {
  // eslint-disable-next-line security/detect-object-injection -- itemKey: ItemKey is a closed four-member union, never external input.
  const item = ITEMS[itemKey];
  return (
    <details {...reveal("up", staggerDelay(index, 100, 80, 500))} className="border-b border-border py-[18px]">
      {/* The design's summary is 28 px high inside 18 px of padding and shows no marker. The summary is
          44 px high (NFR-003) and its -8 px vertical margins give the extra back, so the row keeps the
          design's height and the text stays where the design puts it (Landing.md, A3). */}
      <summary className="-my-2 min-h-11 cursor-pointer list-none py-2 text-[17px] leading-[normal] font-semibold [&::-webkit-details-marker]:hidden">
        {t(locale, "landing", item.question)}
      </summary>
      <p className="mt-2.5 text-[15px] leading-[1.6] text-muted">{t(locale, "landing", item.answer)}</p>
    </details>
  );
}
