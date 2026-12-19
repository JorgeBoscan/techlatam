"use client";

import { usePathname } from "next/navigation";
import { useEffect } from "react";

import { useAppSession } from "@/components/providers/session-provider";
import { apiClient } from "@/lib/api-client";
import type { components } from "@/types/api";

export type UsageScreen = components["schemas"]["UsageScreen"];

// The route segment after the locale -> the screen the server counts. Admin pages are not here on purpose: they are
// never reported. `/jobs/<anything>` is one job's page (the `job` screen); every onboarding step is `onboarding`.
const SEGMENT_SCREEN = new Map<string, UsageScreen>(
  Object.entries({
    today: "today",
    jobs: "jobs",
    applications: "applications",
    "add-job": "add_job",
    "ai-run": "ai_run",
    connect: "connect",
    profile: "profile",
    settings: "settings",
    onboarding: "onboarding",
    oauth: "oauth_consent",
    "privacy-center": "privacy",
  } satisfies Record<string, UsageScreen>),
);

/** The screen a signed-in pathname (`/<locale>/<segment>/...`) counts as, or undefined when it counts as none. */
export function screenForPath(pathname: string): UsageScreen | undefined {
  const [, , segment, sub] = pathname.split("/");
  if (segment === "jobs" && sub) return "job";
  return segment === undefined ? undefined : SEGMENT_SCREEN.get(segment);
}

/**
 * Counts one view of a screen: one POST, same origin, with the session's token like every call, that may outlive the
 * page. It stores nothing in the browser (no cookie, no storage) and a failure is swallowed: counting never shows an
 * error or slows the page.
 */
export function reportScreen(screen: UsageScreen): void {
  apiClient.request("/v1/usage/screen", "post", { body: { screen }, keepalive: true }).catch(() => undefined);
}

/**
 * Renders nothing; reports the screen on every route change of the signed-in app. It must sit inside the session
 * provider and waits for the session: on a cold load the token is not restored yet and the call would be refused.
 */
export function UsageBeacon(): null {
  const pathname = usePathname();
  const signedIn = useAppSession().session !== undefined;
  useEffect(() => {
    const screen = screenForPath(pathname);
    if (signedIn && screen) reportScreen(screen);
  }, [pathname, signedIn]);
  return null;
}
