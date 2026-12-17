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
    const waiting = new Set<HTMLElement>();
    const show = (el: HTMLElement): void => {
      el.classList.add("rv-in");
      waiting.delete(el);
      io.unobserve(el);
    };
    // A page loaded in a background tab: requestAnimationFrame callbacks and IntersectionObserver reports do not run until
    // the tab is shown, so the blocks (and the observing below, which starts in a frame) wait for that. That is by
    // design: nothing needs to reveal what nobody is looking at.
    const io = new IntersectionObserver(
      (entries) => {
        for (const entry of entries) {
          // A block the visitor has scrolled past (its top is above the viewport; a browser reports one that was less than
          // 12 % in view as not intersecting, and sends nothing more) is revealed too, never left hidden.
          if (entry.isIntersecting || entry.boundingClientRect.top < 0) {
            show(entry.target as HTMLElement);
          }
        }
      },
      { threshold: 0.12, rootMargin: "0px 0px -60px 0px" },
    );
    // A jump (End key, an anchor, a dragged scrollbar) can carry a block from below the viewport to above it between two
    // frames. It was "not intersecting" before and is after, and an IntersectionObserver sends nothing for that, so the
    // block would stay hidden for good. Every scroll therefore also reveals the waiting blocks that are now above.
    let scrollFrame = 0;
    const revealPassed = (): void => {
      scrollFrame = 0;
      for (const el of [...waiting]) {
        if (el.getBoundingClientRect().top < 0) {
          show(el);
        }
      }
    };
    const onScroll = (): void => {
      scrollFrame ||= requestAnimationFrame(revealPassed);
    };
    const clearNow = (): void => {
      for (const el of shownAtOnce) {
        el.classList.remove("rv-now");
      }
    };
    const frame = requestAnimationFrame(() => {
      for (const el of targets) {
        if (!el.classList.contains("rv-in")) {
          waiting.add(el);
          io.observe(el);
        }
      }
      requestAnimationFrame(clearNow);
      revealPassed();
    });
    window.addEventListener("scroll", onScroll, { passive: true });
    return () => {
      cancelAnimationFrame(frame);
      cancelAnimationFrame(scrollFrame);
      window.removeEventListener("scroll", onScroll);
      io.disconnect();
      clearNow();
      root.classList.remove("rv-ready");
    };
  }, []);
  return null;
}
