"use client";

import { useLayoutEffect, useState } from "react";

/** The design's one phone/desktop switch (`tl-only-d` / `tl-only-p`): phone at 640 px and below. */
const PHONE_QUERY = "(max-width: 640px)";

/**
 * Whether the viewport is the phone layout, decided in JS so Today mounts only the active layout (never both with
 * one hidden by CSS: the phone and desktop trees differ, and a hidden copy would double every control for assistive
 * technology). `undefined` until the first layout effect, which runs before the browser paints the hydrated frame.
 */
export function useIsPhone(): boolean | undefined {
  const [isPhone, setIsPhone] = useState<boolean | undefined>(undefined);

  useLayoutEffect(() => {
    // jsdom has no matchMedia: a test that has not stubbed one gets the desktop layout.
    if (typeof window.matchMedia !== "function") {
      setIsPhone(false);
      return undefined;
    }
    const query = window.matchMedia(PHONE_QUERY);
    setIsPhone(query.matches);
    const listener = (event: MediaQueryListEvent): void => {
      setIsPhone(event.matches);
    };
    query.addEventListener("change", listener);
    return () => {
      query.removeEventListener("change", listener);
    };
  }, []);

  return isPhone;
}
