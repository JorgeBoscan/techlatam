import { test } from "@playwright/test";

export function skipWhen(condition: boolean, reason: string): void {
  // Playwright's conditional skip: reports as skipped, not passed.
  test.skip(condition, reason);
}
