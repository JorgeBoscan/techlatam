import { cleanup, render } from "@testing-library/react";
import { StrictMode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { reveal, staggerDelay } from "./reveal";
import { RevealObserver } from "./reveal-observer";

type Callback = (entries: { target: Element; isIntersecting: boolean; boundingClientRect: { top: number } }[]) => void;

/** A fake IntersectionObserver the tests drive by hand. */
class FakeObserver {
  static readonly all: FakeObserver[] = [];
  observed = new Set<Element>();
  disconnected = false;
  constructor(
    readonly callback: Callback,
    readonly options: IntersectionObserverInit | undefined,
  ) {
    FakeObserver.all.push(this);
  }
  observe(el: Element): void {
    this.observed.add(el);
  }
  unobserve(el: Element): void {
    this.observed.delete(el);
  }
  disconnect(): void {
    this.disconnected = true;
    this.observed.clear();
  }
  fire(el: Element, isIntersecting: boolean, top = 900): void {
    this.callback([{ target: el, isIntersecting, boundingClientRect: { top } }]);
  }
}

const root = document.documentElement;
let below: HTMLElement;
let above: HTMLElement;

function setup(opts: { reduced?: boolean; io?: boolean } = {}): void {
  vi.stubGlobal(
    "matchMedia",
    vi.fn((q: string) => ({ matches: opts.reduced === true && q.includes("reduce"), media: q })),
  );
  if (opts.io !== false) {
    vi.stubGlobal("IntersectionObserver", FakeObserver);
  } else {
    vi.stubGlobal("IntersectionObserver", undefined);
  }
  // The frames run by hand: a queue, flushed by `frames()`.
  const queue: (() => void)[] = [];
  vi.stubGlobal("requestAnimationFrame", (cb: () => void) => queue.push(cb));
  vi.stubGlobal("cancelAnimationFrame", () => undefined);
  (globalThis as { __frames?: () => void }).__frames = () => {
    while (queue.length > 0) {
      queue.shift()?.();
    }
  };
}

const frames = (): void => {
  (globalThis as { __frames?: () => void }).__frames?.();
};

beforeEach(() => {
  FakeObserver.all.length = 0;
  document.body.innerHTML = "";
  above = document.createElement("div");
  above.dataset["reveal"] = "up";
  above.getBoundingClientRect = () => ({ bottom: -10 }) as DOMRect;
  below = document.createElement("div");
  below.dataset["reveal"] = "right";
  below.getBoundingClientRect = () => ({ bottom: 900 }) as DOMRect;
  document.body.append(above, below);
});

afterEach(() => {
  cleanup();
  root.classList.remove("rv-ready");
  vi.unstubAllGlobals();
});

describe("reveal helpers", () => {
  it("marks an element with its type and delay", () => {
    expect(reveal("up", 120)).toEqual({ "data-reveal": "up", style: { "--reveal-delay": "120ms" } });
    expect(reveal("fade")).toEqual({ "data-reveal": "fade", style: { "--reveal-delay": "0ms" } });
  });

  it("staggers by index and stops at the cap", () => {
    expect([0, 1, 5, 9].map((i) => staggerDelay(i, 120, 100, 520))).toEqual([120, 220, 520, 520]);
  });
});

describe("RevealObserver", () => {
  it("never adds rv-ready under reduced motion", () => {
    setup({ reduced: true });
    render(<RevealObserver />);
    frames();
    expect(root.classList.contains("rv-ready")).toBe(false);
    expect(FakeObserver.all).toHaveLength(0);
  });

  it("never adds rv-ready without IntersectionObserver", () => {
    setup({ io: false });
    render(<RevealObserver />);
    frames();
    expect(root.classList.contains("rv-ready")).toBe(false);
  });

  it("gives targets above the viewport rv-in before rv-ready is added, then drops rv-now", () => {
    setup();
    const order: string[] = [];
    const add = root.classList.add.bind(root.classList);
    vi.spyOn(root.classList, "add").mockImplementation((...tokens: string[]) => {
      order.push(`root+${tokens.join(" ")} above:${String(above.classList.contains("rv-in"))}`);
      add(...tokens);
    });
    render(<RevealObserver />);
    expect(order).toEqual(["root+rv-ready above:true"]);
    expect(above.classList.contains("rv-in")).toBe(true);
    expect(above.classList.contains("rv-now")).toBe(true);
    expect(below.classList.contains("rv-in")).toBe(false);
    frames();
    expect(above.classList.contains("rv-now")).toBe(false);
    expect(FakeObserver.all[0]?.observed.has(below)).toBe(true);
    expect(FakeObserver.all[0]?.observed.has(above)).toBe(false);
    vi.restoreAllMocks();
  });

  it("uses one observer with the design's threshold and margin", () => {
    setup();
    render(<RevealObserver />);
    frames();
    expect(FakeObserver.all).toHaveLength(1);
    expect(FakeObserver.all[0]?.options).toMatchObject({ threshold: 0.12, rootMargin: "0px 0px -60px 0px" });
  });

  it("reveals an intersecting entry once, unobserves it and never takes it back", () => {
    setup();
    render(<RevealObserver />);
    frames();
    const io = FakeObserver.all[0];
    io?.fire(below, false);
    expect(below.classList.contains("rv-in")).toBe(false);
    io?.fire(below, true);
    expect(below.classList.contains("rv-in")).toBe(true);
    expect(io?.observed.has(below)).toBe(false);
    io?.fire(below, false);
    expect(below.classList.contains("rv-in")).toBe(true);
  });

  it("reveals a block the visitor has scrolled past even when the browser called it not intersecting", () => {
    setup();
    render(<RevealObserver />);
    frames();
    const io = FakeObserver.all[0];
    io?.fire(below, false, 400);
    expect(below.classList.contains("rv-in")).toBe(false);
    io?.fire(below, false, -20);
    expect(below.classList.contains("rv-in")).toBe(true);
    expect(io?.observed.has(below)).toBe(false);
  });

  it("on unmount disconnects, removes rv-ready and leaves rv-in", () => {
    setup();
    const { unmount } = render(<RevealObserver />);
    frames();
    FakeObserver.all[0]?.fire(below, true);
    unmount();
    expect(FakeObserver.all[0]?.disconnected).toBe(true);
    expect(root.classList.contains("rv-ready")).toBe(false);
    expect(below.classList.contains("rv-in")).toBe(true);
  });

  it("StrictMode's double mount ends with every target revealed or observed", () => {
    setup();
    render(
      <StrictMode>
        <RevealObserver />
      </StrictMode>,
    );
    frames();
    const live = FakeObserver.all.filter((o) => !o.disconnected);
    expect(live).toHaveLength(1);
    expect(root.classList.contains("rv-ready")).toBe(true);
    for (const el of [above, below]) {
      expect(el.classList.contains("rv-in") || live[0]?.observed.has(el) === true).toBe(true);
    }
  });
});
