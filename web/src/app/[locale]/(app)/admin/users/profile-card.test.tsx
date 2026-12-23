import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { countryOptions } from "@/components/app/forms/onboarding-options";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import type { AdminUserRow } from "@/lib/queries/admin";

import profileSchema from "../../../../../../../schemas/profile.v1.json";
import { ProfileCard } from "./profile-card";

const COUNTRIES = profileSchema.properties.location.properties.country.enum;

function shownCountry(locale: Locale, country: string): string {
  render(
    <ProfileCard
      locale={locale}
      opened={{
        row: { id: "u1", email: "a@example.test" } as AdminUserRow,
        profile: { schema: "profile.v1", location: { country } } as never,
        trigger: null,
      }}
      onClose={() => undefined}
    />,
  );
  const label = screen.getByText(t(locale, "settings", "profile.fields.country.label"), { selector: "dt" });
  return label.nextElementSibling?.textContent ?? "";
}

describe("ProfileCard country", () => {
  const locales: Locale[] = ["en", "es", "pt"];
  for (const locale of locales) {
    it(`names every country profile.v1 allows in ${locale}, never the bare code`, () => {
      for (const code of COUNTRIES) {
        const expected = countryOptions(locale).find((o) => o.code === code)?.label;
        expect(expected).toBeDefined();
        expect(expected).not.toBe(code);
        document.body.innerHTML = "";
        const row = shownCountry(locale, code);
        expect(row).toBe(expected);
      }
    });
  }
});
