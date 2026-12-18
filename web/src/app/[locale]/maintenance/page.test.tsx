import { render, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import MaintenancePage from "./page";

// T041 validation: "its header offers only the paused-safe options, and
// each one works" — decision 34. This is the test that would fail if
// Today, Countries or Connect your AI (none of which do anything while
// paused) were ever added back to this header, which is the one real
// way this property can regress.
describe("MaintenancePage", () => {
  it("offers only sign-in and the settings/data link in its header, for every locale", async () => {
    for (const locale of ["en", "es", "pt"] as const) {
      const page = await MaintenancePage({ params: Promise.resolve({ locale }) });
      const { unmount } = render(page);
      const header = screen.getByRole("banner");
      const links = within(header).getAllByRole("link");
      expect(links).toHaveLength(2);
      for (const forbidden of ["How it works", "Countries", "Connect your AI", "Cómo funciona", "Países"]) {
        expect(within(header).queryByRole("link", { name: forbidden })).toBeNull();
      }
      unmount();
    }
  });

  it('the "Settings and your data" link points at the Privacy center (consents, export and delete account live there)', async () => {
    const page = await MaintenancePage({ params: Promise.resolve({ locale: "en" }) });
    render(page);
    const links = screen.getAllByRole("link");
    const hrefs = links.map((link) => link.getAttribute("href"));
    expect(hrefs).toContain("/en/privacy-center");
    expect(hrefs).toContain("/en/sign-in");
  });
});
