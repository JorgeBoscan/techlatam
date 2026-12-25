process.env.NEXT_PUBLIC_API_MOCK = "1";

import { readFileSync } from "node:fs";
import { resolve } from "node:path";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { Locale } from "@/i18n/locales";
import { apiClient, ApiError } from "@/lib/api-client";
import { resetMockState, setMockLatencyMs, setMockRole } from "@/lib/api-mock";
import { SERVICE_PAUSE_ALLOWED } from "@/lib/api-mock/index-pause";

import { RefreshConfig, RefreshResult } from "./refresh-config";
import { SecondFactorArea } from "./second-factor-gate";

vi.mock("next/navigation", () => ({ usePathname: () => "/en/admin" }));

const PATH = "/v1/admin/settings/refresh";
const ACTIVATED = "Settings activated: 3f9c2b1, 14 files. Takes effect within a minute.";

function Page({ locale = "en" }: { readonly locale?: Locale }): React.ReactElement {
  return (
    <>
      <RefreshConfig locale={locale} />
      <RefreshResult locale={locale} />
    </>
  );
}

function renderPage(wrapInGate = false, locale: Locale = "en") {
  return render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      {wrapInGate ? (
        <SecondFactorArea locale={locale}>
          <Page locale={locale} />
        </SecondFactorArea>
      ) : (
        <Page locale={locale} />
      )}
    </QueryClientProvider>,
  );
}

/** The e2e build's flag the stand-in reads, set before the page renders. */
function outcome(name: string): void {
  window.localStorage.setItem("tl.e2eRefresh", name);
}

function refreshCalls(spy: { mock: { calls: unknown[][] } }): number {
  return spy.mock.calls.filter(([path]) => path === PATH).length;
}

async function press(user: ReturnType<typeof userEvent.setup>): Promise<void> {
  await user.click(await screen.findByRole("button", { name: "Refresh configuration" }));
  await user.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Refresh" }));
}

beforeEach(() => {
  vi.stubEnv("NEXT_PUBLIC_E2E_MOCK_BUILD", "1");
  resetMockState();
  setMockLatencyMs(0);
  setMockRole("admin");
});

afterEach(() => {
  vi.unstubAllEnvs();
  window.localStorage.clear();
  vi.restoreAllMocks();
});

describe("RefreshConfig, before and after the dialog", () => {
  it("idle: one button, no dialog and no request", () => {
    const spy = vi.spyOn(apiClient, "request");
    renderPage();
    expect(screen.getByRole("button", { name: "Refresh configuration" })).toBeTruthy();
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(refreshCalls(spy)).toBe(0);
  });

  it("opens a confirm dialog that says what it does, and still sends nothing", async () => {
    const spy = vi.spyOn(apiClient, "request");
    renderPage();
    await userEvent.setup().click(screen.getByRole("button", { name: "Refresh configuration" }));
    const dialog = await screen.findByRole("dialog", { name: "Refresh configuration?" });
    expect(dialog.textContent).toContain("checks every file and makes them active only if all pass");
    expect(dialog.textContent).toContain("within a minute");
    expect(dialog.textContent).toContain("audit log");
    for (const name of ["Refresh", "Cancel", "Close"]) {
      expect(within(dialog).getByRole("button", { name })).toBeTruthy();
    }
    expect(refreshCalls(spy)).toBe(0);
  });

  it.each(["Cancel", "Close"])("%s closes the dialog and sends nothing", async (name) => {
    const spy = vi.spyOn(apiClient, "request");
    const user = userEvent.setup();
    renderPage();
    await user.click(screen.getByRole("button", { name: "Refresh configuration" }));
    await user.click(within(await screen.findByRole("dialog")).getByRole("button", { name }));
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    expect(refreshCalls(spy)).toBe(0);
    expect(screen.queryByRole("status")).toBeNull();
  });
});

describe("RefreshConfig, a press", () => {
  it("pending: the button says so and a second press sends no second request", async () => {
    setMockLatencyMs(80);
    const spy = vi.spyOn(apiClient, "request");
    const user = userEvent.setup();
    renderPage();
    await press(user);
    const busy = await screen.findByRole("button", { name: "Refreshing…" });
    expect(busy.getAttribute("aria-disabled")).toBe("true");
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    await user.click(busy);
    expect(screen.queryByRole("dialog")).toBeNull();
    await screen.findByText(ACTIVATED);
    expect(refreshCalls(spy)).toBe(1);
  });

  it("activated: the short commit, the file count and when it takes effect, as a status line", async () => {
    renderPage();
    await press(userEvent.setup());
    expect((await screen.findByRole("status")).textContent).toBe(ACTIVATED);
    expect(screen.getByRole("button", { name: "Refresh configuration" })).toBeTruthy();
  });

  it("unchanged: says it was already active", async () => {
    outcome("unchanged");
    renderPage();
    await press(userEvent.setup());
    expect((await screen.findByRole("status")).textContent).toBe("Already active: 3f9c2b1, 14 files.");
  });

  it.each([
    {
      locale: "en",
      outcome: "activated",
      files: 1,
      button: "Refresh configuration",
      confirm: "Refresh",
      line: "Settings activated: 3f9c2b1, 1 file. Takes effect within a minute.",
    },
    {
      locale: "en",
      outcome: "activated",
      files: 7,
      button: "Refresh configuration",
      confirm: "Refresh",
      line: "Settings activated: 3f9c2b1, 7 files. Takes effect within a minute.",
    },
    {
      locale: "en",
      outcome: "unchanged",
      files: 1,
      button: "Refresh configuration",
      confirm: "Refresh",
      line: "Already active: 3f9c2b1, 1 file.",
    },
    {
      locale: "es",
      outcome: "activated",
      files: 1,
      button: "Actualizar la configuración",
      confirm: "Actualizar",
      line: "Ajustes activados: 3f9c2b1, 1 archivo. Se aplican en un minuto.",
    },
    {
      locale: "es",
      outcome: "unchanged",
      files: 7,
      button: "Actualizar la configuración",
      confirm: "Actualizar",
      line: "Ya estaban activos: 3f9c2b1, 7 archivos.",
    },
    {
      locale: "pt",
      outcome: "activated",
      files: 1,
      button: "Atualizar a configuração",
      confirm: "Atualizar",
      line: "Ajustes ativados: 3f9c2b1, 1 arquivo. Valem em até um minuto.",
    },
    {
      locale: "pt",
      outcome: "unchanged",
      files: 7,
      button: "Atualizar a configuração",
      confirm: "Atualizar",
      line: "Já estavam ativos: 3f9c2b1, 7 arquivos.",
    },
  ] as const)("the file count agrees with its number: $locale $outcome $files -> $line", async (c) => {
    vi.spyOn(apiClient, "request").mockResolvedValue({
      outcome: c.outcome,
      origin: "github:3f9c2b1d8e4a5c6b7d0e1f2a3b4c5d6e7f8a9b0c",
      files: c.files,
      jobs_skipped: 0,
      jobs_unskipped: 0,
      unused_job_ids: [],
    });
    const user = userEvent.setup();
    renderPage(false, c.locale);
    await user.click(await screen.findByRole("button", { name: c.button }));
    await user.click(within(await screen.findByRole("dialog")).getByRole("button", { name: c.confirm }));
    expect((await screen.findByRole("status")).textContent).toBe(c.line);
  });

  it("a result stays until the next press, which replaces it", async () => {
    outcome("unchanged");
    const user = userEvent.setup();
    renderPage();
    await press(user);
    await screen.findByText(/Already active/);
    outcome("activated");
    await press(user);
    expect(await screen.findByText(ACTIVATED)).toBeTruthy();
    expect(screen.queryByText(/Already active/)).toBeNull();
  });
});

describe("RefreshConfig, what goes wrong", () => {
  it("422: says the active settings are unchanged and lists every problem as file · path · rule", async () => {
    outcome("invalid");
    renderPage();
    await press(userEvent.setup());
    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toContain("The settings files are not valid. The active settings are unchanged.");
    const items = within(alert).getAllByRole("listitem");
    expect(items).toHaveLength(3);
    expect(items[0]?.textContent).toBe(
      "settings/global.yaml · ai.models[1].price_per_m · is above ai.price_ceiling_per_m",
    );
    expect(items[0]?.className).toContain("break-words");
  });

  it("422 with 50 problems lists all 50, never fewer than were sent", async () => {
    const details = Array.from({ length: 50 }, (_, i) => ({
      file: `f${String(i)}.yaml`,
      path: `p${String(i)}`,
      rule: "r",
    }));
    const body = { error: { code: "settings_invalid", message: "invalid", details } };
    vi.spyOn(apiClient, "request").mockRejectedValue(new ApiError(422, "settings_invalid", "invalid", body));
    renderPage();
    await press(userEvent.setup());
    const alert = await screen.findByRole("alert");
    expect(within(alert).getAllByRole("listitem")).toHaveLength(50);
    expect(within(alert).getByText("f49.yaml · p49 · r")).toBeTruthy();
  });

  it.each([
    ["unreachable", "The data repository could not be read. The active settings are unchanged."],
    ["timeout", "The refresh took too long. The active settings are unchanged."],
  ])("%s: shows the server's fixed message", async (name, message) => {
    outcome(name);
    renderPage();
    await press(userEvent.setup());
    expect((await screen.findByRole("alert")).textContent).toBe(message);
  });

  it("429: says to try again in a minute", async () => {
    outcome("cooldown");
    renderPage();
    await press(userEvent.setup());
    expect((await screen.findByRole("alert")).textContent).toBe(
      "A refresh ran less than a minute ago. Try again in a minute.",
    );
  });

  it("501: says the refresh is not configured", async () => {
    outcome("notconfigured");
    renderPage();
    await press(userEvent.setup());
    expect((await screen.findByRole("alert")).textContent).toBe("Settings refresh is not configured on this server.");
  });

  it.each(["nobody", "network"])(
    "%s: says there was no answer and that the refresh may have gone through",
    async (name) => {
      if (name === "network") vi.spyOn(apiClient, "request").mockRejectedValue(new TypeError("Failed to fetch"));
      else outcome(name);
      renderPage();
      await press(userEvent.setup());
      const text = (await screen.findByRole("alert")).textContent;
      expect(text).toContain("No answer from the server. The refresh may have gone through");
      expect(text).toContain("check the pause state above");
    },
  );

  it("any other 403 says it is not allowed", async () => {
    vi.spyOn(apiClient, "request").mockRejectedValue(
      new ApiError(403, "forbidden", "no", { error: { code: "forbidden", message: "no" } }),
    );
    renderPage();
    await press(userEvent.setup());
    expect((await screen.findByRole("alert")).textContent).toBe("You are not allowed to refresh the configuration.");
  });

  it("403 second_factor_required hands over to the second-factor gate", async () => {
    outcome("factor");
    renderPage(true);
    await press(userEvent.setup());
    expect(await screen.findByLabelText("6-digit code")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Refresh configuration" })).toBeNull();
    expect(screen.queryByRole("alert")).toBeNull();
  });
});

const byName = (a: string, b: string): number => a.localeCompare(b);

describe("the stand-in's service pause allowlist", () => {
  it("lists exactly the admin routes the server's pauseAllowlist lets through a pause", () => {
    const source = readFileSync(resolve(process.cwd(), "../internal/httpapi/killswitch.go"), "utf8");
    const table = /var pauseAllowlist = map\[string\]bool\{([\s\S]*?)\n\}/.exec(source)?.[1] ?? "";
    const server = [...table.matchAll(/"((?:GET|POST|PUT|PATCH|DELETE) \/v1\/admin\/[^"]+)":/g)].map(
      ([, key = ""]) => key,
    );
    expect(server).toContain("POST /v1/admin/settings/refresh");
    const mock = [...SERVICE_PAUSE_ALLOWED];
    mock.sort(byName);
    server.sort(byName);
    expect(mock).toEqual(server);
  });
});
