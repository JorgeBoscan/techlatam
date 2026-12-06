import type { Page } from "@playwright/test";

/**
 * Mock build: signs in from the sign-in page by following "Continue with Google" once the page has hydrated. Before
 * hydration the static fallback's link goes to Today without the one-time sign-in mark (sign-in-card.tsx), so a click
 * that wins that race skips the onboarding resume (signInLanding) and lands on Today. The hydrated link carries
 * `data-signs-in`; waiting for it makes the sign-in deterministic.
 */
export async function signInWithMockGoogle(page: Page): Promise<void> {
  const link = page.getByRole("main").locator("a[data-signs-in]");
  await link.waitFor();
  await link.click();
}
