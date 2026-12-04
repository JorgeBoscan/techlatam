// The landing page shows the same MCP address the connect snippets use,
// through a placeholder in the three translation files, so a dev build shows
// the dev address and no locale can carry a hardcoded one. The address is read
// when `mcp-config.ts` loads (the static export inlines it at build time), so
// each test sets the variable and loads the component afresh.
import { readFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import { render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { type Locale } from "@/i18n/locales";

const LOCALES: readonly Locale[] = ["en", "es", "pt"];
const PRODUCTION_MCP_URL = "https://mcp.techlatam.dev/mcp";
const localesDir = resolve(dirname(fileURLToPath(import.meta.url)), "../../locales");

function landingJson(locale: Locale): string {
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- locale is one of the three literals above.
  return readFileSync(resolve(localesDir, locale, "landing.json"), "utf8");
}

afterEach(() => {
  vi.unstubAllEnvs();
  vi.resetModules();
});

async function renderConnectAi(locale: Locale): Promise<void> {
  vi.resetModules();
  const { LandingConnectAi } = await import("./landing-connect-ai");
  render(<LandingConnectAi locale={locale} />);
}

describe("LandingConnectAi", () => {
  it.each(LOCALES)("%s: shows the MCP address this build was given, in the setup command", async (locale) => {
    vi.stubEnv("NEXT_PUBLIC_MCP_URL", "https://mcp.dev.example.test/mcp");
    await renderConnectAi(locale);
    expect(screen.getByText("claude mcp add --transport http techlatam https://mcp.dev.example.test/mcp")).toBeTruthy();
    expect(document.body.textContent).not.toContain("{mcpUrl}");
    expect(document.body.textContent).not.toContain("techlatam.dev");
  });

  it.each(["", undefined])("falls back to the production address when the variable is %j", async (value) => {
    vi.stubEnv("NEXT_PUBLIC_MCP_URL", value);
    await renderConnectAi("en");
    expect(screen.getByText(`claude mcp add --transport http techlatam ${PRODUCTION_MCP_URL}`)).toBeTruthy();
  });

  it.each(LOCALES)("%s: the translation holds a placeholder, not an address", (locale) => {
    const landing = JSON.parse(landingJson(locale)) as {
      connectAi: { demoCommand: string };
    };
    expect(landing.connectAi.demoCommand).toContain("{mcpUrl}");
    expect(landing.connectAi.demoCommand).not.toMatch(/https?:\/\//);
  });

  it("no translation file names the production MCP host anywhere", () => {
    for (const locale of LOCALES) {
      expect(landingJson(locale), locale).not.toContain("mcp.techlatam.dev");
    }
  });
});
