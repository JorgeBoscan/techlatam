import { render, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { RootRedirect } from "./root-redirect";

vi.mock("@/i18n/locale-env", () => ({
  readBrowserLanguages: () => ["en"],
  readStoredLocale: () => "en",
  readViewerCountry: () => Promise.resolve(undefined),
  storeLocale: vi.fn(),
}));

afterEach(() => {
  vi.unstubAllGlobals();
});

/** Renders the root page at a URL with this hash and returns where it sent the visitor. */
async function redirectedFrom(hash: string): Promise<string> {
  const replace = vi.fn<(url: string) => void>();
  vi.stubGlobal("location", { hash, replace });
  render(<RootRedirect />);
  await waitFor(() => {
    expect(replace).toHaveBeenCalledTimes(1);
  });
  return replace.mock.calls[0]?.[0] ?? "";
}

// v1-32 FR-003: a link such as /#countries keeps its fragment through the root's client redirect.
describe("RootRedirect", () => {
  it("keeps the hash: /#countries goes to /en#countries", async () => {
    expect(await redirectedFrom("#countries")).toBe("/en#countries");
  });

  it("drops a bare #: /# goes to /en", async () => {
    expect(await redirectedFrom("#")).toBe("/en");
  });

  it("with no hash, / goes to /en", async () => {
    expect(await redirectedFrom("")).toBe("/en");
  });
});
