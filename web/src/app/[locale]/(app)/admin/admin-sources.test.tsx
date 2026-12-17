import { render } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { type Locale, localeToBcp47 } from "@/i18n/locales";

import { LastRunTime } from "./admin-sources";

const AT = "2026-12-06T10:15:00Z";
const NOW = "2026-12-17T12:00:00Z";
const SHORT: Intl.DateTimeFormatOptions = {
  month: "short",
  day: "numeric",
  hour: "2-digit",
  minute: "2-digit",
  hourCycle: "h23",
};

describe("LastRunTime (v1-29 FR-001)", () => {
  it.each(["en", "es", "pt"] as const satisfies readonly Locale[])(
    "shows the short date-time of the %s locale under 641 px, on one line",
    (locale) => {
      const { container } = render(<LastRunTime locale={locale} at={AT} now={NOW} />);
      const [short, full] = Array.from(container.querySelectorAll("span"));
      expect(short?.textContent).toBe(new Intl.DateTimeFormat(localeToBcp47(locale), SHORT).format(new Date(AT)));
      expect(short?.className).toContain("whitespace-nowrap");
      expect(short?.className).toContain("min-[641px]:hidden");
      // From 641 px the existing full date (a run from an earlier day keeps its date).
      expect(full?.className).toContain("min-[641px]:inline");
      expect(full?.textContent).toBe(
        new Intl.DateTimeFormat(localeToBcp47(locale), { dateStyle: "medium", timeStyle: "short" }).format(
          new Date(AT),
        ),
      );
    },
  );
});
