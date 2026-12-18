import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import FaqPage from "./page";

describe("FaqPage", () => {
  it("renders all eight questions as disclosures, reachable without JavaScript (details/summary)", async () => {
    const page = await FaqPage({ params: Promise.resolve({ locale: "en" }) });
    const { container } = render(page);
    expect(container.querySelectorAll("details")).toHaveLength(8);
    for (const question of [
      "Is techlatam free?",
      "What do you store about me?",
      "Which countries does it cover?",
      "Where do the jobs come from?",
      "How is the ranking decided?",
      "Do you apply to jobs for me?",
      "Do I need an AI assistant to use it?",
      "How do I delete my account?",
    ]) {
      // `getByText` throws if no match exists — that throw is the assertion.
      screen.getByText(question);
    }
  });

  it("quotes the privacy policy's own wording for the data question, rather than paraphrasing it", async () => {
    const page = await FaqPage({ params: Promise.resolve({ locale: "en" }) });
    render(page);
    expect(screen.getByText(/We never store your CV file, its full text or your contact details/)).toBeTruthy();
  });

  it("the account-deletion answer links to the Privacy center, where that action lives", async () => {
    const page = await FaqPage({ params: Promise.resolve({ locale: "en" }) });
    render(page);
    expect(screen.getByRole("link", { name: "Open the Privacy center" }).getAttribute("href")).toBe(
      "/en/privacy-center",
    );
    expect(screen.getByText(/In the Privacy center, with one action/)).toBeTruthy();
  });

  it("never claims an auto-apply feature exists (F13: assisted only)", async () => {
    const page = await FaqPage({ params: Promise.resolve({ locale: "en" }) });
    render(page);
    expect(screen.getByText(/We never apply on your behalf/)).toBeTruthy();
  });
});
