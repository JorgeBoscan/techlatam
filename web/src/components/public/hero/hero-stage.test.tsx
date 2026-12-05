import { act, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { messages } from "@/i18n/dictionaries";
import { SUPPORTED_LOCALES } from "@/i18n/locales";

import type { Globe } from "./globe";
import { createGlobe } from "./globe";
import { HeroStage } from "./hero-stage";

vi.mock("./globe", () => ({ createGlobe: vi.fn() }));

const copy = messages("en", "hero");
const createGlobeMock = vi.mocked(createGlobe);

let globe: { setActive: ReturnType<typeof vi.fn>; redraw: ReturnType<typeof vi.fn>; destroy: ReturnType<typeof vi.fn> };
let intersect: (isIntersecting: boolean) => void;
let reduced = false;

function stubBrowser(): void {
  vi.stubGlobal(
    "matchMedia",
    vi.fn((query: string) => ({
      matches: query.includes("reduce") ? reduced : false,
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
    })),
  );
  vi.stubGlobal(
    "IntersectionObserver",
    class {
      constructor(callback: (entries: { isIntersecting: boolean }[]) => void) {
        intersect = (isIntersecting) => {
          callback([{ isIntersecting }]);
        };
      }
      observe = vi.fn();
      disconnect = vi.fn();
    },
  );
}

function setTabHidden(hidden: boolean): void {
  Object.defineProperty(document, "hidden", { configurable: true, get: () => hidden });
  act(() => {
    document.dispatchEvent(new Event("visibilitychange"));
  });
}

const counter = (n: number): HTMLElement => screen.getByText(`${String(n)} / 5`);
const advance = (ms: number): void => {
  act(() => {
    vi.advanceTimersByTime(ms);
  });
};
/** The browser is idle after load, for long enough to build the globe (no requestIdleCallback in jsdom: timers). */
const startGlobe = (): void => {
  advance(300);
};
const playButton = (): HTMLElement => screen.getByRole("button", { name: /Pause demo/ });

beforeEach(() => {
  vi.useFakeTimers();
  reduced = false;
  stubBrowser();
  globe = { setActive: vi.fn(), redraw: vi.fn(), destroy: vi.fn() };
  createGlobeMock.mockReturnValue(globe as unknown as Globe);
});

afterEach(() => {
  setTabHidden(false);
  vi.useRealTimers();
  vi.unstubAllGlobals();
  vi.clearAllMocks();
});

describe("HeroStage timer", () => {
  it("starts on scene 1, playing, and moves on every 5 seconds in a loop", () => {
    render(<HeroStage copy={copy} />);
    expect(counter(1)).toBeTruthy();
    expect(playButton().getAttribute("aria-pressed")).toBe("true");
    advance(4800);
    expect(counter(1)).toBeTruthy();
    advance(200);
    expect(counter(2)).toBeTruthy();
    advance(4 * 5000);
    expect(counter(1)).toBeTruthy();
  });

  it("the toggle keeps one name, whatever it is doing; only aria-pressed changes", () => {
    render(<HeroStage copy={copy} />);
    const states: string[] = [];
    for (let i = 0; i < 3; i++) {
      states.push(
        `${playButton().getAttribute("aria-label") ?? ""}|${playButton().getAttribute("aria-pressed") ?? ""}`,
      );
      fireEvent.click(playButton());
    }
    expect(states).toEqual(["Pause demo|true", "Pause demo|false", "Pause demo|true"]);
  });

  it("pause stops the timer and play resumes it", () => {
    render(<HeroStage copy={copy} />);
    fireEvent.click(screen.getByRole("button", { name: "Pause demo" }));
    expect(playButton().getAttribute("aria-label")).toBe("Pause demo");
    expect(playButton().getAttribute("aria-pressed")).toBe("false");
    advance(30_000);
    expect(counter(1)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Pause demo" }));
    advance(5000);
    expect(counter(2)).toBeTruthy();
  });

  it("a chapter button jumps to its scene, marks it current and restarts the 5 seconds", () => {
    render(<HeroStage copy={copy} />);
    advance(3000);
    fireEvent.click(
      screen.getByRole("button", { name: `${copy.scenes.rank.label} — Scene 4: ${copy.scenes.rank.title}` }),
    );
    expect(counter(4)).toBeTruthy();
    expect(screen.getByRole("button", { name: /Scene 4:/ }).getAttribute("aria-current")).toBe("step");
    expect(screen.getByRole("button", { name: /Scene 1:/ }).getAttribute("aria-current")).toBe("false");
    advance(4800);
    expect(counter(4)).toBeTruthy();
    advance(200);
    expect(counter(5)).toBeTruthy();
  });
});

describe("HeroStage pausing", () => {
  it("a hidden tab stops the timer and the globe, a visible one resumes them", () => {
    render(<HeroStage copy={copy} />);
    startGlobe();
    setTabHidden(true);
    expect(globe.setActive).toHaveBeenLastCalledWith(false);
    advance(30_000);
    expect(counter(1)).toBeTruthy();
    setTabHidden(false);
    expect(globe.setActive).toHaveBeenLastCalledWith(true);
    advance(5000);
    expect(counter(2)).toBeTruthy();
  });

  it("an off-screen stage stops the timer and the globe, an on-screen one resumes them", () => {
    render(<HeroStage copy={copy} />);
    startGlobe();
    act(() => {
      intersect(false);
    });
    expect(globe.setActive).toHaveBeenLastCalledWith(false);
    advance(30_000);
    expect(counter(1)).toBeTruthy();
    act(() => {
      intersect(true);
    });
    expect(globe.setActive).toHaveBeenLastCalledWith(true);
    advance(5000);
    expect(counter(2)).toBeTruthy();
  });

  it("the pause button also stops the globe's loop", () => {
    render(<HeroStage copy={copy} />);
    startGlobe();
    fireEvent.click(screen.getByRole("button", { name: "Pause demo" }));
    expect(globe.setActive).toHaveBeenLastCalledWith(false);
  });

  it("the globe redraws when the scene changes, and is released on unmount", () => {
    const { unmount } = render(<HeroStage copy={copy} />);
    startGlobe();
    globe.redraw.mockClear();
    fireEvent.click(screen.getByRole("button", { name: /Scene 2:/ }));
    expect(globe.redraw).toHaveBeenCalled();
    unmount();
    expect(globe.destroy).toHaveBeenCalled();
  });
});

describe("HeroStage reduced motion", () => {
  it("shows scene 4, not playing, and the timer never moves it", () => {
    reduced = true;
    render(<HeroStage copy={copy} />);
    startGlobe();
    expect(counter(4)).toBeTruthy();
    expect(playButton().getAttribute("aria-label")).toBe("Pause demo");
    expect(playButton().getAttribute("aria-pressed")).toBe("false");
    advance(30_000);
    expect(counter(4)).toBeTruthy();
    expect(createGlobeMock).toHaveBeenLastCalledWith(expect.anything(), expect.objectContaining({ reduced: true }));
  });

  it("a visitor can still pick a scene", () => {
    reduced = true;
    render(<HeroStage copy={copy} />);
    fireEvent.click(screen.getByRole("button", { name: /Scene 2:/ }));
    expect(counter(2)).toBeTruthy();
  });
});

describe("HeroStage without WebGL", () => {
  it("shows the static globe when the globe cannot be created", () => {
    createGlobeMock.mockReturnValue(null);
    const { container } = render(<HeroStage copy={copy} />);
    startGlobe();
    expect(container.querySelector('svg circle[r="230"]')).not.toBeNull();
    expect(counter(1)).toBeTruthy();
  });

  it("does not show it once the globe works", () => {
    const { container } = render(<HeroStage copy={copy} />);
    startGlobe();
    expect(container.querySelector('svg circle[r="230"]')).toBeNull();
  });
});

describe("HeroStage globe start", () => {
  const readyState = vi.spyOn(document, "readyState", "get");
  const staticGlobe = (container: HTMLElement): Element | null => container.querySelector('svg circle[r="230"]');

  afterEach(() => {
    readyState.mockReturnValue("complete");
  });

  it("shows the static picture and creates nothing until the browser is idle", () => {
    const { container } = render(<HeroStage copy={copy} />);
    expect(createGlobeMock).not.toHaveBeenCalled();
    expect(staticGlobe(container)).not.toBeNull();
    startGlobe();
    expect(createGlobeMock).toHaveBeenCalledTimes(1);
    expect(staticGlobe(container)).toBeNull();
  });

  it("waits for the load event while the page is still loading", () => {
    readyState.mockReturnValue("loading");
    render(<HeroStage copy={copy} />);
    advance(5000);
    expect(createGlobeMock).not.toHaveBeenCalled();
    act(() => {
      window.dispatchEvent(new Event("load"));
    });
    startGlobe();
    expect(createGlobeMock).toHaveBeenCalledTimes(1);
  });

  it("asks the browser for an idle moment, giving up waiting after 2 seconds", () => {
    const idle = vi.fn((callback: () => void) => {
      callback();
      return 7;
    });
    vi.stubGlobal("requestIdleCallback", idle);
    vi.stubGlobal("cancelIdleCallback", vi.fn());
    const { unmount } = render(<HeroStage copy={copy} />);
    expect(idle).toHaveBeenCalledWith(expect.any(Function), { timeout: 2000 });
    expect(createGlobeMock).toHaveBeenCalledTimes(1);
    unmount(); // while the stub is still there: the cleanup cancels the idle request
  });

  it("a globe that starts while the demo is paused starts stopped", () => {
    render(<HeroStage copy={copy} />);
    fireEvent.click(screen.getByRole("button", { name: "Pause demo" }));
    startGlobe();
    expect(globe.setActive).toHaveBeenCalledWith(false);
  });

  it("creates nothing when the stage goes away before the idle moment", () => {
    const { unmount } = render(<HeroStage copy={copy} />);
    unmount();
    advance(5000);
    expect(createGlobeMock).not.toHaveBeenCalled();
  });
});

describe("HeroStage accessibility", () => {
  it("is a labelled region; every control is a real button of at least 44 px (class)", () => {
    render(<HeroStage copy={copy} />);
    expect(screen.getByRole("region", { name: copy.region })).toBeTruthy();
    expect(screen.getAllByRole("button")).toHaveLength(6);
    expect(playButton().className).toContain("h-11 w-11");
    for (const chapter of screen.getAllByRole("button", { name: /Scene \d:/ })) {
      expect(chapter.className).toContain("min-h-11 min-w-11");
    }
  });

  // WCAG 2.5.3 (label in name): the accessible name of a chapter button starts with the text it shows.
  it.each(SUPPORTED_LOCALES)("each chapter button's name starts with its visible label (%s)", (locale) => {
    const local = messages(locale, "hero");
    render(<HeroStage copy={local} />);
    const chapters = screen.getAllByRole("button", { name: (name) => name.includes(" — ") });
    expect(chapters).toHaveLength(5);
    for (const [i, chapter] of chapters.entries()) {
      const visible = chapter.querySelector("span")?.textContent ?? "";
      expect(visible).not.toBe("");
      expect(chapter.getAttribute("aria-label")?.startsWith(`${visible} — `)).toBe(true);
      expect(chapter.getAttribute("aria-label")).toContain(String(i + 1));
    }
  });

  it("announces the scene through a polite live region", () => {
    render(<HeroStage copy={copy} />);
    expect(counter(1).parentElement?.getAttribute("aria-live")).toBe("polite");
  });
});
