"use client";

import { useLayoutEffect, useState } from "react";

/** The designs' one switch: `tl-only-d` hides at 640 px and below, `tl-only-p` shows there (JobDetail.dc.html). */
const PHONE_QUERY = "(max-width: 640px)";

/**
 * JS-computed phone check, so the page mounts one tree, never both with one hidden by CSS (the "CSS-hidden-but-mounted"
 * shape this project rejected for duplicate alerts and links). `undefined` until the first layout effect, which runs
 * before the browser paints the hydrated frame, so neither tree ever paints on the wrong width.
 */
export function useIsPhoneViewport(): boolean | undefined {
  const [isPhone, setIsPhone] = useState<boolean | undefined>(undefined);

  useLayoutEffect(() => {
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
