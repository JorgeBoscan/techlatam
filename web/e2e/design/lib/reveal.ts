import { expect, type Page } from "@playwright/test";

/** Two animation frames: the observer's callbacks and the class changes they cause have run. */
const frames = (page: Page): Promise<void> =>
  page.evaluate(
    () =>
      new Promise<void>((done) => {
        requestAnimationFrame(() => {
          requestAnimationFrame(() => {
            done();
          });
        });
      }),
  );

/**
 * Brings the landing page to its end state, the one the design shows (the scroll reveal hides each block until
 * it is scrolled to): scrolls the whole page in half-screen steps the way a visitor would, waits until every
 * `[data-reveal]` block is in and its transition has ended, then returns to the top. Nothing is forced: the page's
 * own observer reveals the blocks. Without the reveal (reduced motion) it only scrolls.
 */
export async function revealAll(page: Page): Promise<void> {
  const { height, step } = await page.evaluate(() => ({
    height: document.documentElement.scrollHeight,
    step: Math.round(window.innerHeight / 2),
  }));
  for (let y = 0; y <= height; y += step) {
    await page.evaluate((to) => {
      window.scrollTo(0, to);
    }, y);
    await frames(page);
  }
  await expect
    .poll(() =>
      page.evaluate(() => ({
        hidden: [...document.querySelectorAll("[data-reveal]")].filter(
          (el) => document.documentElement.classList.contains("rv-ready") && !el.classList.contains("rv-in"),
        ).length,
        moving: document.getAnimations().filter((a) => a instanceof CSSTransition).length,
      })),
    )
    .toEqual({ hidden: 0, moving: 0 });
  await page.evaluate(() => {
    window.scrollTo(0, 0);
  });
  await expect.poll(() => page.evaluate(() => window.scrollY)).toBe(0);
}
