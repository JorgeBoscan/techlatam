import type { Page } from "@playwright/test";

import type { ScreenRow } from "../lib/rows";

// `/`, the language-neutral entry. No render draws it (v0-40; docs/DECISIONS.md): it is built from the design system
// (the `surface` card, `border`, 44 px link rows, the display font). `design` and `reference` name the closest
// centred-card render, NotFound, only because the tool needs a file to hold the row to; the checklist (Root.md) is
// written from the design system, not from that file.
const row: ScreenRow = {
  screen: "root",
  design: "NotFound.dc.html",
  checklist: "Root.md",
  reference: "NotFound.png",
  route: "/",
  states: [
    {
      // The chooser is inside <noscript> (a visitor with JavaScript never sees it, maintainer 2026-12-05), so this state
      // shows what a visitor without JavaScript gets: the page is loaded with every script blocked and the <noscript>
      // markup is put on the page as it stands.
      name: "default",
      prepare: async (page: Page): Promise<void> => {
        await page.route("**/*.js", (route) => route.abort());
        await page.goto("/");
        await page.evaluate(() => {
          const noscript = document.querySelector("noscript");
          if (noscript === null) throw new Error("no <noscript> on /");
          const holder = document.createElement("div");
          holder.innerHTML = noscript.textContent;
          noscript.replaceWith(holder);
        });
      },
    },
  ],
};

export default row;
