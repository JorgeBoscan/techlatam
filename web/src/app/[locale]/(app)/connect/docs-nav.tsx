"use client";

import { type ReactElement, useEffect, useState } from "react";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

/** The page's sections, in the design's order: the anchor (`#quick`...) and the heading key it is labelled with. */
export const DOC_SECTIONS = [
  { id: "quick", label: "quickStart.heading" },
  { id: "tokens", label: "tokens.heading" },
  { id: "tools", label: "tools.heading" },
  { id: "source", label: "source.heading" },
  { id: "limits", label: "limits.heading" },
] as const;

/**
 * The docs side nav (ConnectAI.dc.html `nav[aria-label="On this page"]`): a "Docs" eyebrow and one link per section,
 * 14 px, the current one on `panel` with radius 6. The design draws "Quick start" as the current link; here the
 * current link follows the section the visitor jumped to (the URL hash), and is "Quick start" once the hash is read and
 * names none. Plain `#anchor` links, so the jump works
 * without the script and the browser's own scroll and history do the rest.
 *
 * The links are drawn 33 px high on a 35 px pitch (padding 8, 14 px text, a 2 px gap), under the 44 px minimum, at
 * every width: the design's look is kept and an invisible `::after` closes the gap between neighbours, so every pixel
 * of the column is a hit area of exactly one link (maintainer, 2026-12-04, "as large as fits"). That is the pitch, not
 * 44 px: the box-measuring touch helper flags these on a phone until WP15 teaches it to count `::after`.
 */
export function DocsNav({ locale }: { readonly locale: Locale }): ReactElement {
  // No section is current until the hash has been read (v1-29): the static page cannot know the hash, so a first
  // paint of "Quick start" would jump to the linked section after hydration.
  const [current, setCurrent] = useState<string | undefined>(undefined);

  useEffect(() => {
    function sync(): void {
      const hash = window.location.hash.slice(1);
      if (DOC_SECTIONS.some((section) => section.id === hash)) setCurrent(hash);
      else if (hash.length === 0) setCurrent((now) => now ?? DOC_SECTIONS[0].id); // a hash naming no section marks none
    }
    sync();
    window.addEventListener("hashchange", sync);
    return () => {
      window.removeEventListener("hashchange", sync);
    };
  }, []);

  return (
    <nav aria-label={t(locale, "connect", "docs.label")} className="flex max-w-60 flex-[1_1_200px] flex-col gap-0.5">
      <div className="px-2.5 pb-2">
        <span className="text-[12px] font-bold tracking-[0.08em] text-accent-text uppercase">
          {t(locale, "connect", "docs.eyebrow")}
        </span>
      </div>
      {DOC_SECTIONS.map((section) => (
        <a
          key={section.id}
          href={`#${section.id}`}
          aria-current={current === section.id ? "location" : undefined}
          className={`relative block rounded-md px-2.5 py-2 text-[14px] after:absolute after:-inset-y-px after:inset-x-0 after:content-[''] ${
            current === section.id ? "bg-panel text-text" : "bg-transparent text-muted"
          }`}
        >
          {t(locale, "connect", section.label)}
        </a>
      ))}
    </nav>
  );
}
