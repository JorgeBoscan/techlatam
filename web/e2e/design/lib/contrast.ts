import type { Page } from "@playwright/test";

/**
 * Every visible text node against the colour it is drawn on (WCAG AA: 4.5, or 3 for large text). Colours are read
 * from the computed style and normalised through a canvas, so any CSS colour syntax works; the background is the
 * nearest ancestor with a non-transparent fill. Returns the failures, worst first.
 */
// eslint-disable-next-line max-lines-per-function -- one measurement script run inside the browser, copied whole from settings.spec.ts so it reads as one unit
export async function lowContrast(page: Page, scope = "body"): Promise<string[]> {
  // eslint-disable-next-line complexity -- same script, a single in-browser walk over the text nodes
  return page.evaluate((root) => {
    const canvas = document.createElement("canvas").getContext("2d", { willReadFrequently: true });
    if (!canvas) throw new Error("no canvas");
    const rgba = (css: string): [number, number, number, number] => {
      canvas.clearRect(0, 0, 1, 1);
      canvas.fillStyle = "#000";
      canvas.fillStyle = css;
      canvas.fillRect(0, 0, 1, 1);
      const d = canvas.getImageData(0, 0, 1, 1).data;
      return [d[0] ?? 0, d[1] ?? 0, d[2] ?? 0, (d[3] ?? 0) / 255];
    };
    const lum = ([r, g, b]: number[]): number => {
      const f = (v: number): number => {
        const c = v / 255;
        return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
      };
      return 0.2126 * f(r ?? 0) + 0.7152 * f(g ?? 0) + 0.0722 * f(b ?? 0);
    };
    const backdrop = (el: Element | null): [number, number, number] => {
      for (let node = el; node; node = node.parentElement) {
        const c = rgba(getComputedStyle(node).backgroundColor);
        if (c[3] > 0.99) return [c[0], c[1], c[2]];
      }
      const page = rgba(getComputedStyle(document.body).backgroundColor);
      return [page[0], page[1], page[2]];
    };
    const failures: { text: string; ratio: number }[] = [];
    const walker = document.createTreeWalker(document.querySelector(root) ?? document.body, NodeFilter.SHOW_TEXT);
    for (let n = walker.nextNode(); n; n = walker.nextNode()) {
      const el = n.parentElement;
      const text = (n.textContent ?? "").trim();
      if (!el || !text) continue;
      const box = el.getBoundingClientRect();
      const style = getComputedStyle(el);
      if (box.width === 0 || box.height === 0 || style.visibility === "hidden" || el.closest("[aria-hidden='true']"))
        continue;
      if (el.closest("[disabled]")) continue;
      const fg = rgba(style.color);
      const bg = backdrop(el);
      const mix = (f: number, b: number): number => f * fg[3] + b * (1 - fg[3]);
      const mixed = [mix(fg[0], bg[0]), mix(fg[1], bg[1]), mix(fg[2], bg[2])];
      const [a, b] = [lum(mixed), lum(bg)];
      const ratio = (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05);
      const px = parseFloat(style.fontSize);
      const large = px >= 24 || (px >= 18.66 && Number(style.fontWeight) >= 700);
      if (ratio < (large ? 3 : 4.5)) failures.push({ text: text.slice(0, 40), ratio: Math.round(ratio * 100) / 100 });
    }
    failures.sort((x, y) => x.ratio - y.ratio);
    return failures.map((f) => `${String(f.ratio)}:1 "${f.text}"`);
  }, scope);
}
