import { render } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { forwardedQuery, OAuthRedirect } from "./oauth-redirect";

const ID = "11111111-1111-4111-8111-111111111111";

describe("forwardedQuery", () => {
  it("keeps a UUID request id", () => {
    expect(forwardedQuery(`?request=${ID}`)).toBe(`?request=${ID}`);
  });

  it("drops a malformed request id and every unknown parameter", () => {
    expect(forwardedQuery("?request=not-a-uuid&code=x&state=y")).toBe("");
    expect(forwardedQuery(`?request=${ID}&redirect_to=https://evil.example&x=1`)).toBe(`?request=${ID}`);
  });

  it("keeps only the two errors the API sends", () => {
    expect(forwardedQuery("?error=invalid_request")).toBe("?error=invalid_request");
    expect(forwardedQuery("?error=server_error")).toBe("?error=server_error");
    expect(forwardedQuery("?error=access_denied")).toBe("");
    expect(forwardedQuery("")).toBe("");
  });
});

describe("OAuthRedirect", () => {
  const replace = vi.fn();

  beforeEach(() => {
    replace.mockReset();
    vi.stubGlobal("location", { search: `?request=${ID}&junk=1`, replace });
    // The country lookup is a network call in the root page too; here the viewer has none.
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new Error("offline")));
    vi.spyOn(window.navigator, "languages", "get").mockReturnValue(["es-MX"]);
    window.localStorage.clear();
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it("goes to the negotiated locale's page with only the request id", async () => {
    render(<OAuthRedirect />);
    await vi.waitFor(() => {
      expect(replace).toHaveBeenCalledWith(`/es/oauth?request=${ID}`);
    });
  });

  it("uses the stored language like the root page does", async () => {
    window.localStorage.setItem("tl.locale", "pt");
    render(<OAuthRedirect />);
    await vi.waitFor(() => {
      expect(replace).toHaveBeenCalledWith(`/pt/oauth?request=${ID}`);
    });
  });
});
