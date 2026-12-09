import { POINT_STRIDE } from "./globe-data";
import { type GlobePalette, readGlobePalette } from "./globe-palette";
import { FRAGMENT_SHADER, VERTEX_SHADER } from "./globe-shaders";

// The hero's WebGL points globe, ported from docs/design/pages/Main.dc.html.
// Raw WebGL, our own code, no library. `createGlobe` returns null when WebGL or
// the shaders are not available; the stage then shows the static globe.

export interface Globe {
  /** The loop runs while active (playing, on screen, tab visible) and, once stopped, only until the camera has settled. */
  setActive(active: boolean): void;
  /** Draw again (scene changed, theme changed). */
  redraw(): void;
  destroy(): void;
}

export interface GlobeOptions {
  /** The vertex buffer (globe-data.ts); built by the caller, in slices. */
  points: Float32Array;
  /** The current scene, 0 to 4; the camera eases toward that scene's view. */
  getScene(): number;
  /** prefers-reduced-motion: one still frame, no loop. */
  reduced: boolean;
}

/** zoom, fade, other (alpha of the other continents), lift, sway, lat, lon. */
type View = readonly [number, number, number, number, number, number, number];

// The camera for each scene: find (0), filter (1), the rest (2 to 4).
const VIEWS: readonly View[] = [
  [0.62, 1, 1, -0.1, 1, -12, -60],
  [1.35, 1, 0.3, -0.55, 0.15, -14, -66],
  [1.05, 0.4, 1, 0, 1, -18, -64],
];
const START_VIEW: View = [0.74, 1, 1, 0, 1, -18, -64];
const PHONE_MAX_PX = 640; // the design's phone breakpoint
const EASE = 0.045;
const STILL_TIME = 4;
const SETTLED = 0.002;
const D = Math.PI / 180;
const UNIFORMS = ["Asp", "Fade", "Other", "Lift", "Rot", "Time", "Scale", "Size", "Land", "Acc", "Head"] as const;

interface Gpu {
  readonly gl: WebGLRenderingContext;
  readonly program: WebGLProgram;
  readonly buffer: WebGLBuffer;
  readonly count: number;
  readonly loc: ReadonlyMap<string, WebGLUniformLocation | null>;
}

interface Frame {
  readonly view: View;
  readonly pointer: { readonly x: number; readonly y: number };
  readonly palette: GlobePalette;
  readonly time: number;
}

function compile(gl: WebGLRenderingContext, type: number, source: string): WebGLShader | null {
  const shader = gl.createShader(type);
  if (!shader) {
    return null;
  }
  gl.shaderSource(shader, source);
  gl.compileShader(shader);
  if (gl.getShaderParameter(shader, gl.COMPILE_STATUS)) {
    return shader;
  }
  gl.deleteShader(shader);
  return null;
}

function link(gl: WebGLRenderingContext): WebGLProgram | null {
  const vertex = compile(gl, gl.VERTEX_SHADER, VERTEX_SHADER);
  const fragment = compile(gl, gl.FRAGMENT_SHADER, FRAGMENT_SHADER);
  const program = vertex && fragment ? gl.createProgram() : null;
  if (program && vertex && fragment) {
    gl.attachShader(program, vertex);
    gl.attachShader(program, fragment);
    gl.linkProgram(program);
  }
  // The program keeps what it linked; the shader objects are not needed afterwards, linked or not.
  for (const shader of [vertex, fragment]) {
    if (shader) {
      gl.deleteShader(shader);
    }
  }
  if (program && !gl.getProgramParameter(program, gl.LINK_STATUS)) {
    gl.deleteProgram(program);
    return null;
  }
  return program;
}

function setupGpu(canvas: HTMLCanvasElement, points: Float32Array): Gpu | null {
  const gl = canvas.getContext("webgl", { alpha: true, antialias: true, premultipliedAlpha: false });
  const program = gl ? link(gl) : null;
  if (!gl || !program) {
    return null;
  }
  const buffer = gl.createBuffer();
  gl.bindBuffer(gl.ARRAY_BUFFER, buffer);
  gl.bufferData(gl.ARRAY_BUFFER, points, gl.STATIC_DRAW);
  gl.useProgram(program);
  const aPos = gl.getAttribLocation(program, "aPos");
  const aInfo = gl.getAttribLocation(program, "aInfo");
  gl.enableVertexAttribArray(aPos);
  gl.vertexAttribPointer(aPos, 3, gl.FLOAT, false, POINT_STRIDE * 4, 0);
  gl.enableVertexAttribArray(aInfo);
  gl.vertexAttribPointer(aInfo, 4, gl.FLOAT, false, POINT_STRIDE * 4, 12);
  gl.enable(gl.BLEND);
  gl.blendFuncSeparate(gl.SRC_ALPHA, gl.ONE_MINUS_SRC_ALPHA, gl.ONE, gl.ONE_MINUS_SRC_ALPHA);
  const loc = new Map(UNIFORMS.map((name) => [name, gl.getUniformLocation(program, `u${name}`)] as const));
  return { gl, program, buffer, count: points.length / POINT_STRIDE, loc };
}

function rotation(lonC: number, latC: number): Float32Array {
  const a = -lonC * D;
  const b = latC * D;
  const [ca, sa] = [Math.cos(a), Math.sin(a)] as const;
  const [cb, sb] = [Math.cos(b), Math.sin(b)] as const;
  return new Float32Array([ca, sb * sa, -cb * sa, 0, cb, sb, sa, -sb * ca, cb * ca]);
}

function resize(canvas: HTMLCanvasElement): void {
  // On a phone the canvas is drawn at 1.5x at most (44% fewer pixels than 2x); the round points stay smooth.
  const dpr = Math.min(window.devicePixelRatio || 1, window.innerWidth <= PHONE_MAX_PX ? 1.5 : 2);
  const w = Math.max(1, Math.round(canvas.clientWidth * dpr));
  const h = Math.max(1, Math.round(canvas.clientHeight * dpr));
  if (canvas.width !== w || canvas.height !== h) {
    canvas.width = w;
    canvas.height = h;
  }
}

const uniform = (gpu: Gpu, name: string): WebGLUniformLocation | null => gpu.loc.get(name) ?? null;

/** One frame. The aspect correction (uAsp) keeps the globe round on any canvas size. */
function paint(gpu: Gpu, canvas: HTMLCanvasElement, frame: Frame): void {
  const { gl } = gpu;
  const [zoom, fade, other, lift, sway, lat, lon] = frame.view;
  resize(canvas);
  gl.viewport(0, 0, canvas.width, canvas.height);
  gl.clearColor(0, 0, 0, 0);
  gl.clear(gl.COLOR_BUFFER_BIT);
  const lonC = lon + 26 * sway * Math.sin(frame.time * 0.11) + frame.pointer.x * 14;
  const m = Math.min(canvas.width, canvas.height);
  gl.uniformMatrix3fv(uniform(gpu, "Rot"), false, rotation(lonC, lat + frame.pointer.y * 8));
  gl.uniform2f(uniform(gpu, "Asp"), m / canvas.width, m / canvas.height);
  gl.uniform1f(uniform(gpu, "Time"), frame.time);
  gl.uniform1f(uniform(gpu, "Scale"), zoom);
  gl.uniform1f(uniform(gpu, "Fade"), fade);
  gl.uniform1f(uniform(gpu, "Other"), other);
  gl.uniform1f(uniform(gpu, "Lift"), lift);
  gl.uniform1f(uniform(gpu, "Size"), m * 0.0062 * Math.max(1, zoom / 0.8));
  gl.uniform3fv(uniform(gpu, "Land"), frame.palette.land);
  gl.uniform3fv(uniform(gpu, "Acc"), frame.palette.accent);
  gl.uniform3fv(uniform(gpu, "Head"), frame.palette.head);
  gl.drawArrays(gl.POINTS, 0, gpu.count);
}

/** Moves `from` toward `to` by `k` of the way; `gap` is how far it still was. */
function ease(from: View, to: View, k: number): { view: View; gap: number } {
  const next = from.map((v, i) => v + ((to.at(i) ?? v) - v) * k);
  const gap = Math.max(...from.map((v, i) => Math.abs((to.at(i) ?? v) - v)));
  return { view: next as unknown as View, gap };
}

interface Loop {
  setActive(active: boolean): void;
  schedule(): void;
  stop(): void;
}

/**
 * The animation loop. `draw(time)` returns true while it still has somewhere to go.
 * While active, time advances and frames never stop; once inactive, frames go on only
 * until `draw` settles, and time stands still.
 */
function createLoop(draw: (time: number) => boolean): Loop {
  let raf = 0;
  let active = true;
  let clock = 0;
  let last = 0;
  const frame = (now: number): void => {
    raf = 0;
    clock += active ? Math.min((now - last) / 1000, 0.1) : 0;
    last = now;
    if (draw(clock) || active) {
      raf = requestAnimationFrame(frame);
    }
  };
  const schedule = (): void => {
    if (raf === 0) {
      last = performance.now();
      raf = requestAnimationFrame(frame);
    }
  };
  return {
    setActive(next) {
      active = next;
      schedule();
    },
    schedule,
    stop() {
      if (raf !== 0) {
        cancelAnimationFrame(raf);
        raf = 0;
      }
    },
  };
}

interface Pointer {
  x: number;
  y: number;
  tx: number;
  ty: number;
}

/** The globe leans a little toward the pointer: x and y ease toward tx and ty (-1 to 1, from the window). */
function trackPointer(pointer: Pointer): () => void {
  const onMove = (e: PointerEvent): void => {
    pointer.tx = (e.clientX / window.innerWidth) * 2 - 1;
    pointer.ty = (e.clientY / window.innerHeight) * 2 - 1;
  };
  window.addEventListener("pointermove", onMove, { passive: true });
  return () => {
    window.removeEventListener("pointermove", onMove);
  };
}

export function createGlobe(canvas: HTMLCanvasElement, options: GlobeOptions): Globe | null {
  const gpu = setupGpu(canvas, options.points);
  if (!gpu) {
    return null;
  }
  let view = START_VIEW;
  let palette = readGlobePalette(canvas);
  const pointer: Pointer = { x: 0, y: 0, tx: 0, ty: 0 };
  /** A frame at `time`, the camera easing toward the current scene (all the way, under reduced motion). */
  const draw = (time: number): boolean => {
    pointer.x += (pointer.tx - pointer.x) * 0.05;
    pointer.y += (pointer.ty - pointer.y) * 0.05;
    const target = VIEWS.at(Math.min(options.getScene(), 2)) ?? START_VIEW;
    const eased = ease(view, target, options.reduced ? 1 : EASE);
    view = eased.view;
    paint(gpu, canvas, { view, pointer, palette, time });
    return eased.gap > SETTLED;
  };
  const loop = createLoop(draw);
  const show = (): void => {
    if (options.reduced) {
      draw(STILL_TIME);
    } else {
      loop.schedule();
    }
  };
  const untrack = trackPointer(pointer);
  const resizeObserver = typeof ResizeObserver === "function" ? new ResizeObserver(show) : null;
  resizeObserver?.observe(canvas);
  show();
  return {
    setActive(active) {
      if (!options.reduced) {
        loop.setActive(active);
      }
    },
    redraw() {
      palette = readGlobePalette(canvas);
      show();
    },
    // The GPU resources go; the context itself is not lost on purpose: React may run the effect again on the
    // same canvas (reduced motion changing, StrictMode), and a lost context cannot come back. It is freed
    // with the canvas element when the stage unmounts.
    destroy() {
      loop.stop();
      untrack();
      resizeObserver?.disconnect();
      gpu.gl.deleteBuffer(gpu.buffer);
      gpu.gl.deleteProgram(gpu.program);
    },
  };
}
