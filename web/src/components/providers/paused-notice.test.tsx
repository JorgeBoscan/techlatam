process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { mockTransport, resetMockState, setMockLatencyMs } from "@/lib/api-mock";

import { PausedGate } from "./paused-notice";
import { SessionProvider } from "./session-provider";

let pathname = "/en/today";
vi.mock("next/navigation", () => ({
  usePathname: () => pathname,
  useRouter: () => ({ push: vi.fn() }),
  useSearchParams: () => new URLSearchParams(),
}));

function renderApp(locale: "en" | "es" | "pt" = "en") {
  return render(
    <QueryClientProvider client={new QueryClient()}>
      <SessionProvider locale={locale}>
        <PausedGate locale={locale}>
          <p>the page</p>
        </PausedGate>
      </SessionProvider>
    </QueryClientProvider>,
  );
}

async function pause(): Promise<void> {
  await mockTransport.request("/v1/me/pause", "post");
}

beforeEach(() => {
  pathname = "/en/today";
  resetMockState();
  setMockLatencyMs(0);
});

describe("the paused banner (F21)", () => {
  it("shows for a paused account only, politely, with the page still there", async () => {
    await pause();
    renderApp();
    const banner = await screen.findByTestId("paused-banner");
    expect(banner.getAttribute("role")).toBe("status");
    expect(banner.textContent).toContain("Your account is paused.");
    expect(banner.textContent).toContain("Resume to see your jobs and use your AI again.");
    expect(within(banner).getByRole("button", { name: /^Resume/ })).toBeTruthy();
  });

  it("is not there for an active account", async () => {
    renderApp();
    await screen.findByText("the page");
    expect(screen.queryByTestId("paused-banner")).toBeNull();
    expect(screen.queryByRole("button", { name: "Resume" })).toBeNull();
  });

  it("asks the endpoint once on Resume, and the banner goes with the notice", async () => {
    const user = userEvent.setup();
    await pause();
    const spy = vi.spyOn(mockTransport, "request");
    renderApp();
    await user.click(within(await screen.findByTestId("paused-banner")).getByRole("button", { name: /^Resume/ }));
    await waitFor(() => {
      expect(screen.queryByTestId("paused-banner")).toBeNull();
    });
    expect(screen.getByText("the page")).toBeTruthy();
    expect(spy.mock.calls.filter(([path]) => path === "/v1/me/resume")).toHaveLength(1);
  });

  it("does not resume by itself: a session that reads paused stays paused", async () => {
    await pause();
    const spy = vi.spyOn(mockTransport, "request");
    renderApp();
    await screen.findByTestId("paused-banner");
    expect(spy.mock.calls.some(([path]) => path === "/v1/me/resume")).toBe(false);
  });
});

// FR-001: a page with the banner and the notice lists two Resume buttons; a screen reader user tells them apart by name.
describe.each([
  ["en", "Resume", "Your account is paused."],
  ["es", "Reanudar", "Tu cuenta está en pausa."],
  ["pt", "Retomar", "Sua conta está pausada."],
] as const)("the two Resume buttons are told apart by name (%s)", (locale, label, sentence) => {
  it("gives the banner's button the label and the banner sentence, the notice's the label alone", async () => {
    pathname = `/${locale}/today`;
    await pause();
    renderApp(locale);
    const banner = within(await screen.findByTestId("paused-banner")).getByRole("button");
    const notice = within(screen.getByTestId("paused-notice")).getByRole("button");
    const names = [banner, notice].map((b) => b.getAttribute("aria-labelledby"));
    expect(names[1]).toBeNull();
    expect(screen.getByRole("button", { name: label })).toBe(notice);
    expect(screen.getByRole("button", { name: `${label} ${sentence}` })).toBe(banner);
  });
});

describe("the paused notice (F21)", () => {
  it("replaces Today, with the same words, Resume and a way to the Privacy center", async () => {
    await pause();
    renderApp();
    const notice = await screen.findByTestId("paused-notice");
    expect(screen.queryByText("the page")).toBeNull(); // never Today's normal content
    expect(notice.querySelector("h1")?.textContent).toBe("Your account is paused");
    expect(notice.textContent).toContain("Resume to see your jobs and use your AI again.");
    expect(notice.textContent).toContain("Your data rights still work.");
    expect(screen.getByRole("link", { name: "Open the Privacy center" }).getAttribute("href")).toBe(
      "/en/privacy-center",
    );
    expect(notice.querySelector("button")?.textContent).toBe("Resume");
  });

  it.each(["/en/applications", "/en/jobs/abc", "/en/admin", "/en/profile", "/en/ai-run"])(
    "replaces %s too",
    async (path) => {
      pathname = path;
      await pause();
      renderApp();
      await screen.findByTestId("paused-notice");
      expect(screen.queryByText("the page")).toBeNull();
    },
  );

  it.each(["/en/settings", "/en/privacy-center"])("leaves %s as it is, under the banner", async (path) => {
    pathname = path;
    await pause();
    renderApp();
    await screen.findByTestId("paused-banner");
    expect(screen.getByText("the page")).toBeTruthy();
    expect(screen.queryByTestId("paused-notice")).toBeNull();
  });

  it("shows nothing of the kind for an active account", async () => {
    renderApp();
    await screen.findByText("the page");
    expect(screen.queryByTestId("paused-notice")).toBeNull();
  });

  it("goes when Resume is pressed, and the page comes back", async () => {
    const user = userEvent.setup();
    await pause();
    renderApp();
    await user.click(within(await screen.findByTestId("paused-notice")).getByRole("button", { name: "Resume" }));
    expect(await screen.findByText("the page")).toBeTruthy();
    expect(screen.queryByTestId("paused-notice")).toBeNull();
  });
});

// FR-002: the header is read again on every measurement, so a header that is replaced or resized moves the offsets.
describe("the sticky offsets follow the header", () => {
  const callbacks: (() => void)[] = [];
  const observed = new Set<Element>();

  function stubHeader(height: number): HTMLElement {
    const header = document.createElement("header");
    Object.defineProperty(header, "offsetHeight", { value: height, configurable: true });
    document.body.append(header);
    return header;
  }

  beforeEach(() => {
    callbacks.length = 0;
    observed.clear();
    vi.stubGlobal(
      "ResizeObserver",
      class {
        constructor(callback: () => void) {
          callbacks.push(callback);
        }
        observe(el: Element): void {
          observed.add(el);
        }
        unobserve(el: Element): void {
          observed.delete(el);
        }
        disconnect(): void {
          observed.clear();
        }
      },
    );
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    document.querySelectorAll("header").forEach((h) => {
      h.remove();
    });
  });

  const headerHeight = (): string => document.documentElement.style.getPropertyValue("--tl-header-h");

  it("measures a header that was replaced after mount, and watches the new one", async () => {
    const first = stubHeader(64);
    await pause();
    const { unmount } = renderApp();
    await screen.findByTestId("paused-banner");
    expect(headerHeight()).toBe("64px");

    first.remove();
    const second = stubHeader(96);
    act(() => {
      callbacks.forEach((callback) => {
        callback();
      });
    });
    expect(headerHeight()).toBe("96px");
    expect(observed.has(second)).toBe(true);
    expect(observed.has(first)).toBe(false);

    unmount();
    expect(headerHeight()).toBe("");
    expect(document.documentElement.style.getPropertyValue("--tl-banner-h")).toBe("");
  });

  it("measures a header whose height changed", async () => {
    const header = stubHeader(64);
    await pause();
    renderApp();
    await screen.findByTestId("paused-banner");
    Object.defineProperty(header, "offsetHeight", { value: 120, configurable: true });
    act(() => {
      callbacks.forEach((callback) => {
        callback();
      });
    });
    expect(headerHeight()).toBe("120px");
  });
});
