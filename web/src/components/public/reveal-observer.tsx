"use client";

import { useEffect } from "react";

/**
 * Mounted once on the landing page. Adds `rv-ready` to <html> and reveals each `[data-reveal]` block, once, when
 * 12 % of it is in view (the bottom 60 px excluded). Under reduced motion, or without IntersectionObserver, it
 * does nothing, so nothing is ever hidden. Blocks already above the viewport (an anchor, back navigation) are
 * shown at once, before `rv-ready` hides anything.
 */
export function RevealObserver(): null {
  useEffect(() => {
    if (window.matchMedia("(prefers-reduced-motion: reduce)").matches || typeof IntersectionObserver !== "function") {
      return;
    }
    const root = document.documentElement;
    const targets = [...document.querySelectorAll<HTMLElement>("[data-reveal]")];
    const shownAtOnce = targets.filter(
      (el) => !el.classList.contains("rv-in") && el.getBoundingClientRect().bottom <= 0,
    );
    for (const el of shownAtOnce) {
      el.classList.add("rv-in", "rv-now");
    }
    root.classList.add("rv-ready");
    // Reading a layout property paints the hidden start state before the first reveal, so the hero animates in.
    root.getBoundingClientRect();
    const io = new IntersectionObserver(
      (entries) => {
        for (const entry of entries) {
          // A block the visitor has scrolled past (its top is above the viewport; a browser reports one that was less than
          // 12 % in view as not intersecting, and sends nothing more) is revealed too, never left hidden.
          if (entry.isIntersecting || entry.boundingClientRect.top < 0) {
            entry.target.classList.add("rv-in");
            io.unobserve(entry.target);
          }
        }
      },
      { threshold: 0.12, rootMargin: "0px 0px -60px 0px" },
    );
    const clearNow = (): void => {
      for (const el of shownAtOnce) {
        el.classList.remove("rv-now");
      }
    };
    const frame = requestAnimationFrame(() => {
      for (const el of targets) {
        if (!el.classList.contains("rv-in")) {
          io.observe(el);
        }
      }
      requestAnimationFrame(clearNow);
    });
    return () => {
      cancelAnimationFrame(frame);
      io.disconnect();
      clearNow();
      root.classList.remove("rv-ready");
    };
  }, []);
  return null;
}
