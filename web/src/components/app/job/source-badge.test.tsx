import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import type { components } from "@/types/api";

import { SourceBadge, SourceTag } from "./source-badge";

type Source = components["schemas"]["Source"];

const SOURCE: Source = {
  name: "Greenhouse",
  type: "ats",
  url: "https://example.org/jobs/1",
  attribution: "via Greenhouse",
  retrieved_at: "2026-11-02T10:00:00.000Z",
};

describe("SourceBadge (T076, FR-035)", () => {
  it("renders the source's name, a link to the source page, and a locale-formatted last-checked date", () => {
    render(<SourceBadge source={SOURCE} locale="en" />);

    const link = screen.getByRole("link", { name: /View on Greenhouse/i });
    expect(link.getAttribute("href")).toBe(SOURCE.url);
    expect(link.getAttribute("target")).toBe("_blank");
    expect(link.getAttribute("rel")).toBe("noopener noreferrer");
    expect(screen.getByText("Greenhouse")).toBeTruthy();

    // Locale-formatted, not the raw ISO timestamp (T076 step 1: "a raw
    // ISO timestamp is a defect"). A positive control, not just an
    // absence check: the formatted date must actually appear.
    expect(screen.queryByText(SOURCE.retrieved_at)).toBeNull();
    expect(screen.getByText(/Nov 2, 2026/)).toBeTruthy();
  });

  it("still renders the badge for an old retrieved_at date — never omits the badge for an absent/old field", () => {
    const old: Source = { ...SOURCE, retrieved_at: "2020-01-01T00:00:00.000Z" };
    render(<SourceBadge source={old} locale="en" />);

    screen.getByRole("link", { name: /View on Greenhouse/i });
    expect(screen.getByText(/Jan 1, 2020/)).toBeTruthy();
  });

  it("formats the last-checked date per locale (es), not a fixed English string", () => {
    render(<SourceBadge source={SOURCE} locale="es" />);
    // If the es dictionary/Intl formatting were dropped, this would read
    // the same as the English assertion above instead.
    expect(screen.getByText(/2 nov 2026/i)).toBeTruthy();
  });

  it("uses the Spanish label for the external link's accessible name, not the English fallback", () => {
    render(<SourceBadge source={SOURCE} locale="es" />);
    // `job.json`'s es `sourceBadge.viewOn` entry drives this; it is not
    // the same string as the English one. Checked by actually setting
    // es's `sourceBadge.viewOn` equal to the English string and confirming
    // this and the next test both fail — `t()` throws on a missing key
    // rather than silently falling back to en, so a real translation gap
    // cannot hide behind English text matching here by accident.
    expect(screen.getByRole("link", { name: /Ver en Greenhouse/i })).toBeTruthy();
    expect(screen.queryByRole("link", { name: /^View on Greenhouse/i })).toBeNull();
  });

  it("uses the Portuguese label for the external link's accessible name, not the English fallback", () => {
    render(<SourceBadge source={SOURCE} locale="pt" />);
    expect(screen.getByRole("link", { name: /Ver em Greenhouse/i })).toBeTruthy();
    expect(screen.queryByRole("link", { name: /^View on Greenhouse/i })).toBeNull();
  });

  it("never references a logo asset", () => {
    const { container } = render(<SourceBadge source={SOURCE} locale="en" />);
    expect(container.querySelector("img, svg")).toBeNull();
  });

  it("has no prop that can disable or omit the badge — a type-level check, not only a rendering one", () => {
    // Defined, never invoked: the point is the `@ts-expect-error` below,
    // checked by `tsc --noEmit`, not a runtime call. `source` is
    // required (T076: "not behind a `showSource`-style flag") — if it
    // ever becomes optional, the line below stops erroring and this
    // directive itself fails `tsc --noEmit` ("unused @ts-expect-error").
    function callWithoutSource(): void {
      // @ts-expect-error -- `source` is required; omitting it must not type-check.
      SourceBadge({ locale: "en" });
    }
    expect(typeof callWithoutSource).toBe("function");
  });
});

describe("SourceTag (Today.dc.html, FR-035)", () => {
  const NOW = Date.parse("2026-11-02T12:00:00.000Z");

  it.each([
    ["2026-11-02T11:59:30.000Z", "via Greenhouse · checked 1 min ago"],
    ["2026-11-02T10:00:00.000Z", "via Greenhouse · checked 2 h ago"],
    ["2026-10-30T12:00:00.000Z", "via Greenhouse · checked 3 d ago"],
  ])("reads the age of %s as the design's 'checked ...' text", (retrieved_at, text) => {
    render(<SourceTag source={{ ...SOURCE, retrieved_at }} locale="en" now={NOW} />);
    expect(screen.getByTestId("source-tag").textContent).toBe(text);
  });

  it("shows the attribution alone in its compact (phone) form", () => {
    render(<SourceTag source={SOURCE} locale="en" now={NOW} compact />);
    expect(screen.getByTestId("source-tag").textContent).toBe("via Greenhouse");
  });

  it("names the site of a job the user added", () => {
    const added: Source = { ...SOURCE, type: "user_added", name: "example.org", attribution: "Added by you" };
    render(<SourceTag source={added} locale="en" now={NOW} />);
    expect(screen.getByTestId("source-tag").textContent).toBe("Added by you, from example.org");
  });

  it("is translated, not the English fallback", () => {
    render(<SourceTag source={{ ...SOURCE, retrieved_at: "2026-11-02T10:00:00.000Z" }} locale="es" now={NOW} />);
    expect(screen.getByTestId("source-tag").textContent).toBe("via Greenhouse · revisado hace 2 h");
  });

  it("is a dashed, mono, 11 px tag, not a link", () => {
    render(<SourceTag source={SOURCE} locale="en" now={NOW} />);
    const tag = screen.getByTestId("source-tag");
    expect(tag.className).toContain("border-dashed");
    expect(tag.className).toContain("font-mono");
    expect(tag.className).toContain("text-[11px]");
    expect(tag.closest("a")).toBeNull();
  });
});
