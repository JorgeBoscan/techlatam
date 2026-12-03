import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import HowItWorksPage from "./page";

describe("HowItWorksPage", () => {
  it("renders all five steps and the four guarantees, in English", async () => {
    const page = await HowItWorksPage({ params: Promise.resolve({ locale: "en" }) });
    render(page);
    expect(screen.getByRole("heading", { level: 1 }).textContent).toBe(
      "From public job feeds to jobs you can actually take.",
    );
    for (const title of [
      "We read public job feeds",
      "We check who can apply",
      "We rank with fixed rules",
      "Your own assistant does the reasoning",
      "You apply, always",
    ]) {
      // `getByRole` throws if no match exists — that throw is the assertion.
      screen.getByRole("heading", { name: title });
    }
    screen.getByText("We never apply to a job for you.");
  });

  it("links onward to Sources and FAQ, and to sign-in and connect-ai, with real hrefs (no JavaScript required)", async () => {
    const page = await HowItWorksPage({ params: Promise.resolve({ locale: "en" }) });
    render(page);
    expect(screen.getByRole("link", { name: "Where our jobs come from" }).getAttribute("href")).toBe("/en/sources");
    expect(screen.getByRole("link", { name: "Questions and answers" }).getAttribute("href")).toBe("/en/faq");
    expect(screen.getByRole("link", { name: "Continue with Google" }).getAttribute("href")).toBe("/en/sign-in");
    expect(screen.getByRole("link", { name: "Connect your AI assistant" }).getAttribute("href")).toBe("/en/connect-ai");
  });

  it.each(["es", "pt"] as const)(
    "renders its own translated heading for %s, not the English fallback",
    async (locale) => {
      const page = await HowItWorksPage({ params: Promise.resolve({ locale }) });
      render(page);
      const heading = screen.getByRole("heading", { level: 1 }).textContent;
      expect(heading).not.toBe("From public job feeds to jobs you can actually take.");
    },
  );
});
