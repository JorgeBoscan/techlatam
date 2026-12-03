"use client";

import { useLayoutEffect, useState } from "react";

/** Tailwind's own `md` breakpoint (`filters-desktop.tsx`'s `md:block`) — one definition, so "desktop" means the same width everywhere this mission draws the line. */
const DESKTOP_QUERY = "(min-width: 768px)";

/**
 * JS-computed viewport check, not a CSS one (T082/T083's switch). The
 * board and the grouped list are two structurally different trees, not
 * one tree a CSS class hides a copy of — so picking between them must
 * not mount both and hide one with `hidden md:block`, which is the exact
 * "CSS-hidden-but-mounted" shape this mission has rejected three times
 * already (duplicate `role="alert"`, duplicate Today nav links, and
 * `filters-desktop.tsx`'s own aside). Unmounting the inactive view
 * instead means the decision has to be made in JS.
 *
 * Returns `undefined` until the first effect runs — the caller (see
 * `use-applications-view.ts`) renders a loading state for that one tick
 * rather than guessing, so neither view ever paints on the wrong
 * viewport even for a frame. `useLayoutEffect`, not `useEffect`: it runs
 * before the browser paints the hydrated frame, so there is nothing to
 * guess during hydration either.
 */
export function useIsDesktopViewport(): boolean | undefined {
  const [isDesktop, setIsDesktop] = useState<boolean | undefined>(undefined);

  useLayoutEffect(() => {
    const query = window.matchMedia(DESKTOP_QUERY);
    setIsDesktop(query.matches);
    const listener = (event: MediaQueryListEvent): void => {
      setIsDesktop(event.matches);
    };
    query.addEventListener("change", listener);
    return () => {
      query.removeEventListener("change", listener);
    };
  }, []);

  return isDesktop;
}
