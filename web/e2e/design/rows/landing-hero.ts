import { expect, type Page } from "@playwright/test";

import { revealAll } from "../lib/reveal";
import type { ScreenRow, ScreenState } from "../lib/rows";

// docs/design/pages/Main.dc.html, the hero: the five scenes (s0 to s4), the
// paused control strip (notPlaying), prefers-reduced-motion and the no-WebGL
// fallback (glFailed). Evidence: out/landing-hero/<state>-<width>[-dark].png.

const STAGE = (page: Page) => page.getByRole("region", { name: "Animated demo of how techlatam works" });

/** The play/pause button keeps one name; its state is `aria-pressed`. */
const TOGGLE = "Pause demo";

/** The globe starts once the page has loaded and the browser is idle; until then the static picture shows. */
const globeReady = async (page: Page): Promise<void> => {
  // The page is shown in its end state first (the scroll reveal), before any scene is driven.
  await revealAll(page);
  await expect(STAGE(page).locator('svg circle[r="230"]')).toHaveCount(0, { timeout: 10_000 });
};

/** Jump to scene `index` with its chapter button and let the camera settle; the scene is still playing. */
function scene(index: number, name: string): ScreenState {
  return {
    name,
    prepare: async (page: Page): Promise<void> => {
      await globeReady(page);
      await STAGE(page)
        .getByRole("button", { name: `Scene ${String(index + 1)}:` })
        .click();
      await expect(STAGE(page).getByText(`${String(index + 1)} / 5`)).toBeVisible();
      // The globe eases toward the scene's view (about 1.5 s) and has no state to wait on; a scene lasts 5 s.
      // eslint-disable-next-line sonarjs/no-fixed-wait-in-tests -- the camera easing is not observable from the DOM.
      await page.waitForTimeout(2000);
    },
  };
}

/** Every later page load in `page` gets no WebGL context (the source's glFailed state). */
export async function blockWebGL(page: Page): Promise<void> {
  await page.addInitScript(() => {
    // eslint-disable-next-line @typescript-eslint/unbound-method -- called back below with its own `this`.
    const original = HTMLCanvasElement.prototype.getContext;
    HTMLCanvasElement.prototype.getContext = function (this: HTMLCanvasElement, type: string): null {
      return type.startsWith("webgl") ? null : (original.call(this, type) as null);
    } as typeof original;
  });
}

const row: ScreenRow = {
  screen: "landing-hero",
  design: "MainBg.dc.html",
  checklist: "LandingHero.md",
  reference: "Main.png",
  route: "/en",
  states: [
    { name: "default", prepare: globeReady },
    scene(0, "s0"),
    scene(1, "s1"),
    scene(2, "s2"),
    scene(3, "s3"),
    scene(4, "s4"),
    {
      name: "notPlaying",
      prepare: async (page: Page): Promise<void> => {
        await globeReady(page);
        await STAGE(page).getByRole("button", { name: TOGGLE }).click();
        await expect(STAGE(page).getByRole("button", { name: TOGGLE })).toHaveAttribute("aria-pressed", "false");
      },
    },
    {
      name: "reducedMotion",
      reducedMotion: true,
      prepare: async (page: Page): Promise<void> => {
        await globeReady(page);
        // Scene 4 shown still: the toggle is not pressed (not playing) and the 4th chapter is current.
        await expect(STAGE(page).getByRole("button", { name: TOGGLE })).toHaveAttribute("aria-pressed", "false");
        await expect(STAGE(page).getByRole("button", { name: /Scene 4/ })).toHaveAttribute("aria-current", "step");
      },
    },
    {
      name: "glFailed",
      prepare: async (page: Page): Promise<void> => {
        // No WebGL: the page reloads with getContext("webgl") returning null.
        await blockWebGL(page);
        await page.reload();
        await page.waitForLoadState("networkidle");
        await revealAll(page);
      },
    },
  ],
};

export default row;
