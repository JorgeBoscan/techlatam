import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { createGlobe } from "./globe";
import { globePointSlices, POINT_STRIDE } from "./globe-data";

/** Runs the slicer to its end: the vertex buffer. */
function build(): { points: Float32Array; slices: number } {
  const slicer = globePointSlices();
  let slices = 0;
  for (let next = slicer.next(); ; next = slicer.next()) {
    if (next.done === true) {
      return { points: next.value, slices };
    }
    slices++;
  }
}
const { points: POINTS, slices: SLICES } = build();
import { parseCssColor, readGlobePalette } from "./globe-palette";

type Spy = ReturnType<typeof vi.fn>;

// A WebGL context that records calls: any method is a spy (`spy(name)`), constants are numbers.
function fakeGl(options: { compiles?: boolean; links?: boolean } = {}): {
  gl: WebGLRenderingContext;
  spy: (name: string) => Spy;
} {
  const calls = new Map<string, Spy>();
  const spyFor = (name: string): Spy => {
    const existing = calls.get(name) ?? vi.fn(name.startsWith("create") ? () => ({}) : undefined);
    calls.set(name, existing);
    return existing;
  };
  const answers = new Map<string, unknown>([
    ["getShaderParameter", () => options.compiles ?? true],
    ["getProgramParameter", () => options.links ?? true],
    ["getUniformLocation", (_program: unknown, uniform: string) => uniform],
    ["getExtension", () => ({ loseContext: spyFor("loseContext") })],
  ]);
  const gl = new Proxy(
    {},
    { get: (_target, name: string) => answers.get(name) ?? (name === name.toUpperCase() ? 1 : spyFor(name)) },
  );
  return { gl: gl as WebGLRenderingContext, spy: spyFor };
}

function canvasWith(gl: WebGLRenderingContext | null, size: { width: number; height: number }): HTMLCanvasElement {
  const canvas = document.createElement("canvas");
  Object.defineProperty(canvas, "clientWidth", { value: size.width });
  Object.defineProperty(canvas, "clientHeight", { value: size.height });
  vi.spyOn(canvas, "getContext").mockReturnValue(gl);
  return canvas;
}

beforeEach(() => {
  vi.stubGlobal("matchMedia", () => ({ matches: false }));
  vi.useFakeTimers({ toFake: ["requestAnimationFrame", "cancelAnimationFrame", "performance"] });
});
afterEach(() => {
  vi.unstubAllGlobals();
  vi.useRealTimers();
  vi.restoreAllMocks();
});

describe("globe data", () => {
  it("is built in slices, not as one block: it yields about every 1000 sphere points", () => {
    expect(SLICES).toBeGreaterThanOrEqual(10);
    expect(SLICES).toBeLessThanOrEqual(15);
  });

  it("builds land, Latin America, 12 routes and a ring and a dot for 9 cities", () => {
    const data = POINTS;
    expect(data.length % POINT_STRIDE).toBe(0);
    const kinds = new Map<number, number>();
    for (let i = 3; i < data.length; i += POINT_STRIDE) {
      const kind = data.at(i) ?? -1;
      kinds.set(kind, (kinds.get(kind) ?? 0) + 1);
    }
    expect(kinds.get(0)).toBeGreaterThan(1000);
    expect(kinds.get(1)).toBeGreaterThan(300);
    expect(kinds.get(2)).toBe(12 * 71);
    expect(kinds.get(3)).toBe(9);
    expect(kinds.get(4)).toBe(9);
  });
});

describe("globe palette", () => {
  it("reads hex and functional colours into 0..1 channels, and zeros for anything else", () => {
    const hex = (digits: string): string => `#${digits}`;
    expect(parseCssColor(hex("ff8000"))).toEqual([1, 128 / 255, 0]);
    expect(parseCssColor(` ${hex("f80")} `)).toEqual([1, 136 / 255, 0]);
    expect(parseCssColor(["rgb", "(255, 0, 51)"].join(""))).toEqual([1, 0, 0.2]);
    expect(parseCssColor("not a colour")).toEqual([0, 0, 0]);
  });

  it("follows the theme variables: the accent is --color-accent-text, the route head depends on the theme", () => {
    const root = document.documentElement;
    const hex = (digits: string): string => `#${digits}`;
    root.style.setProperty("--color-accent-text", hex("102030"));
    root.style.setProperty("--color-accent-deep", hex("405060"));
    root.style.setProperty("--color-text", hex("708090"));
    root.style.setProperty("--color-muted", hex("a0b0c0"));
    vi.stubGlobal("matchMedia", () => ({ matches: false }));
    expect(readGlobePalette(root).accent).toEqual(parseCssColor(hex("102030")));
    expect(readGlobePalette(root).head).toEqual(parseCssColor(hex("405060")));
    root.classList.add("dark");
    expect(readGlobePalette(root).head).toEqual(parseCssColor(hex("708090")));
    root.classList.remove("dark");
    root.removeAttribute("style");
    vi.unstubAllGlobals();
  });
});

describe("createGlobe", () => {
  it("gives null, so the stage shows the static globe, when there is no WebGL context", () => {
    expect(
      createGlobe(canvasWith(null, { width: 100, height: 100 }), { points: POINTS, getScene: () => 0, reduced: false }),
    ).toBeNull();
  });

  it("gives null when a shader does not compile, or the program does not link", () => {
    for (const broken of [{ compiles: false }, { links: false }]) {
      const fake = fakeGl(broken);
      expect(
        createGlobe(canvasWith(fake.gl, { width: 100, height: 100 }), {
          points: POINTS,
          getScene: () => 0,
          reduced: false,
        }),
      ).toBeNull();
    }
  });

  it("deletes the shaders after linking, and the shaders and program when linking fails", () => {
    const ok = fakeGl();
    createGlobe(canvasWith(ok.gl, { width: 100, height: 100 }), { points: POINTS, getScene: () => 0, reduced: false });
    expect(ok.spy("deleteShader")).toHaveBeenCalledTimes(2);
    expect(ok.spy("deleteProgram")).not.toHaveBeenCalled();
    const bad = fakeGl({ links: false });
    createGlobe(canvasWith(bad.gl, { width: 100, height: 100 }), { points: POINTS, getScene: () => 0, reduced: false });
    expect(bad.spy("deleteShader")).toHaveBeenCalledTimes(2);
    expect(bad.spy("deleteProgram")).toHaveBeenCalledTimes(1);
  });

  it("deletes both shaders, and makes no program, when a shader does not compile", () => {
    const fake = fakeGl({ compiles: false });
    createGlobe(canvasWith(fake.gl, { width: 100, height: 100 }), {
      points: POINTS,
      getScene: () => 0,
      reduced: false,
    });
    expect(fake.spy("deleteShader")).toHaveBeenCalledTimes(2);
    expect(fake.spy("createProgram")).not.toHaveBeenCalled();
  });

  it("keeps the globe round: the aspect correction scales the longer side down", () => {
    const fake = fakeGl();
    const canvas = canvasWith(fake.gl, { width: 800, height: 400 });
    const globe = createGlobe(canvas, { points: POINTS, getScene: () => 0, reduced: false });
    vi.advanceTimersToNextFrame();
    expect(fake.spy("uniform2f")).toHaveBeenCalledWith("uAsp", 0.5, 1);
    globe?.destroy();
    const tall = fakeGl();
    createGlobe(canvasWith(tall.gl, { width: 300, height: 600 }), {
      points: POINTS,
      getScene: () => 0,
      reduced: false,
    });
    vi.advanceTimersToNextFrame();
    expect(tall.spy("uniform2f")).toHaveBeenCalledWith("uAsp", 1, 0.5);
  });

  it("draws at most 2x pixels, and 1.5x on a phone-width window", () => {
    vi.stubGlobal("devicePixelRatio", 3);
    const sizeAt = (innerWidth: number): number => {
      vi.stubGlobal("innerWidth", innerWidth);
      const canvas = canvasWith(fakeGl().gl, { width: 400, height: 400 });
      createGlobe(canvas, { points: POINTS, getScene: () => 0, reduced: false });
      vi.advanceTimersToNextFrame();
      return canvas.width;
    };
    expect(sizeAt(1440)).toBe(800);
    expect(sizeAt(641)).toBe(800);
    expect(sizeAt(640)).toBe(600); // the CSS phone breakpoint is "width <= 640px"
    expect(sizeAt(639)).toBe(600);
  });

  it("loops while active, stops once settled when not, and starts again when active", () => {
    const fake = fakeGl();
    const globe = createGlobe(canvasWith(fake.gl, { width: 400, height: 400 }), {
      points: POINTS,
      getScene: () => 0,
      reduced: false,
    });
    for (let i = 0; i < 400; i++) {
      vi.advanceTimersToNextFrame();
    }
    expect(vi.getTimerCount()).toBe(1);
    globe?.setActive(false);
    for (let i = 0; i < 400; i++) {
      vi.advanceTimersToNextFrame();
    }
    expect(vi.getTimerCount()).toBe(0);
    const drawn = fake.spy("drawArrays").mock.calls.length;
    globe?.setActive(true);
    vi.advanceTimersToNextFrame();
    expect(fake.spy("drawArrays").mock.calls.length).toBeGreaterThan(drawn);
    expect(vi.getTimerCount()).toBe(1);
  });

  it("while paused the camera still settles on a newly chosen scene, then stops", () => {
    const fake = fakeGl();
    let scene = 0;
    const globe = createGlobe(canvasWith(fake.gl, { width: 400, height: 400 }), {
      points: POINTS,
      getScene: () => scene,
      reduced: false,
    });
    globe?.setActive(false);
    for (let i = 0; i < 400; i++) {
      vi.advanceTimersToNextFrame();
    }
    scene = 1;
    globe?.redraw();
    expect(vi.getTimerCount()).toBe(1);
    for (let i = 0; i < 400; i++) {
      vi.advanceTimersToNextFrame();
    }
    expect(vi.getTimerCount()).toBe(0);
  });

  it("time stands still while paused, even as the camera settles", () => {
    const fake = fakeGl();
    let scene = 0;
    const globe = createGlobe(canvasWith(fake.gl, { width: 400, height: 400 }), {
      points: POINTS,
      getScene: () => scene,
      reduced: false,
    });
    globe?.setActive(false);
    for (let i = 0; i < 400; i++) {
      vi.advanceTimersToNextFrame();
    }
    const times = (): unknown[] =>
      fake
        .spy("uniform1f")
        .mock.calls.filter((call: unknown[]) => call[0] === "uTime")
        .map((call: unknown[]) => call[1]);
    const before = times().length;
    const frozen = times().at(-1);
    scene = 1;
    globe?.redraw();
    for (let i = 0; i < 400; i++) {
      vi.advanceTimersToNextFrame();
    }
    expect(times().length).toBeGreaterThan(before + 10);
    expect(new Set(times().slice(before - 1))).toEqual(new Set([frozen]));
  });

  it("under reduced motion draws a still frame and never loops", () => {
    const fake = fakeGl();
    const globe = createGlobe(canvasWith(fake.gl, { width: 400, height: 400 }), {
      points: POINTS,
      getScene: () => 3,
      reduced: true,
    });
    expect(fake.spy("drawArrays")).toHaveBeenCalledTimes(1);
    expect(fake.spy("uniform1f")).toHaveBeenCalledWith("uTime", 4);
    globe?.setActive(true);
    expect(vi.getTimerCount()).toBe(0);
    globe?.redraw();
    expect(fake.spy("drawArrays")).toHaveBeenCalledTimes(2);
  });

  it("releases the buffer, the program and the pointer listener on destroy, and leaves the canvas reusable", () => {
    const fake = fakeGl();
    const remove = vi.spyOn(window, "removeEventListener");
    const globe = createGlobe(canvasWith(fake.gl, { width: 400, height: 400 }), {
      points: POINTS,
      getScene: () => 0,
      reduced: false,
    });
    globe?.destroy();
    expect(fake.spy("deleteBuffer")).toHaveBeenCalled();
    expect(fake.spy("deleteProgram")).toHaveBeenCalled();
    // The context is kept (a lost one cannot be reused by the next globe on the same canvas).
    expect(fake.spy("loseContext")).not.toHaveBeenCalled();
    expect(remove).toHaveBeenCalledWith("pointermove", expect.any(Function));
    expect(vi.getTimerCount()).toBe(0);
  });
});
