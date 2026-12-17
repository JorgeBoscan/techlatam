"use client";

import { useEffect, useRef, useState } from "react";

import { reveal } from "../reveal";
import { createGlobe, type Globe } from "./globe";
import { buildPointsWhenIdle } from "./globe-start";
import { css } from "./hero-css";
import { type HeroCopy, sceneCopies } from "./scenes";
import { FilterScene, FindScene, ProfileScene } from "./scenes-intake";
import { AskScene, RankScene } from "./scenes-result";
import { useHeroPlayer } from "./use-hero-player";

// The hero's animated stage, ported from docs/design/pages/Main.dc.html: the points
// globe, five scenes of 5 s, a counter with the scene title, and the controls.
// Without JavaScript the first scene shows, still.

// In scene order: find, filter, profile, rank, ask.
const SCENE_VIEWS = [FindScene, FilterScene, ProfileScene, RankScene, AskScene] as const;

/** The globe as a still picture, for browsers without WebGL (the source's glFailed state). */
function StaticGlobe(): React.ReactElement {
  return (
    <svg aria-hidden="true" viewBox="0 0 520 520" preserveAspectRatio="xMidYMid meet" className="block h-full w-full">
      <g fill="none" className="stroke-border" strokeWidth="1.2">
        <circle cx="260" cy="260" r="230" />
        <ellipse cx="260" cy="260" rx="80" ry="230" />
        <ellipse cx="260" cy="260" rx="160" ry="230" />
        <ellipse cx="260" cy="260" rx="230" ry="80" />
        <ellipse cx="260" cy="260" rx="230" ry="160" />
        <line x1="30" y1="260" x2="490" y2="260" />
        <line x1="260" y1="30" x2="260" y2="490" />
      </g>
      <g
        fill="none"
        className="stroke-accent"
        strokeWidth="2"
        strokeLinecap="round"
        strokeDasharray="2 7"
        opacity="0.85"
      >
        <path d="M120 120 Q 170 260 210 360" />
        <path d="M380 110 Q 300 220 225 362" />
        <path d="M450 230 Q 330 290 232 370" />
        <path d="M90 300 Q 150 360 205 375" />
      </g>
      <g className="fill-accent">
        <circle cx="120" cy="120" r="5" />
        <circle cx="380" cy="110" r="5" />
        <circle cx="450" cy="230" r="5" />
        <circle cx="90" cy="300" r="5" />
      </g>
      <circle cx="218" cy="368" r="16" className="fill-accent" opacity="0.18" />
      <circle cx="218" cy="368" r="7" className="fill-accent" />
    </svg>
  );
}

function PlayIcon({ playing }: { readonly playing: boolean }): React.ReactElement {
  return (
    <svg aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="currentColor">
      {playing ? (
        <>
          <rect x="6" y="5" width="4" height="14" rx="1" />
          <rect x="14" y="5" width="4" height="14" rx="1" />
        </>
      ) : (
        <path d="M8 5v14l11-7z" />
      )}
    </svg>
  );
}

function Controls({
  copy,
  scene,
  run,
  playing,
  onToggle,
  onGo,
}: {
  readonly copy: HeroCopy;
  readonly scene: number;
  readonly run: number;
  readonly playing: boolean;
  readonly onToggle: () => void;
  readonly onGo: (scene: number) => void;
}): React.ReactElement {
  return (
    <div className="tl-needs-js-collapse absolute right-0 bottom-0 left-0 flex items-center gap-2.5 border-t border-border bg-panel px-3 py-2">
      <button
        type="button"
        onClick={onToggle}
        aria-label={copy.toggle}
        aria-pressed={playing}
        className="tl-needs-js flex h-11 w-11 flex-none cursor-pointer items-center justify-center rounded-lg border border-border bg-surface text-text"
      >
        <PlayIcon playing={playing} />
      </button>
      <div className="flex min-w-0 flex-auto gap-1.5 max-[380px]:gap-1">
        {sceneCopies(copy).map(({ id, title, label }, i) => (
          <button
            key={id}
            type="button"
            onClick={() => {
              onGo(i);
            }}
            aria-label={copy.sceneAria
              .replace("{label}", label)
              .replace("{n}", String(i + 1))
              .replace("{title}", title)}
            aria-current={i === scene ? "step" : "false"}
            className={`tl-needs-js flex min-h-11 min-w-11 flex-1 basis-0 cursor-pointer flex-col justify-center gap-1.5 border-0 bg-transparent p-0 text-left text-[11px] font-semibold ${i === scene ? "text-accent-text" : "text-muted"}`}
          >
            <span className="overflow-hidden text-ellipsis whitespace-nowrap">{label}</span>
            <span className="block h-1 overflow-hidden rounded-[2px] bg-chip">
              {i < scene && <span className="block h-1 bg-accent" />}
              {i === scene && <span key={run} className={`block h-1 bg-accent ${css("fill")}`} />}
            </span>
          </button>
        ))}
      </div>
    </div>
  );
}

/**
 * Keeps the globe in step with the player: loop on while running, redraw when the scene or the theme changes.
 * Returns whether the canvas shows the globe; until it does (and for good when WebGL is missing) the static
 * picture fills the same box, so nothing moves when the globe starts.
 */
function useGlobe(
  canvasRef: React.RefObject<HTMLCanvasElement | null>,
  player: { scene: number; running: boolean; reduced: boolean },
): boolean {
  const [live, setLive] = useState(false);
  const globe = useRef<Globe | null>(null);
  const scene = useRef(player.scene);
  scene.current = player.scene;
  const { reduced, running } = player;
  const runningNow = useRef(running);
  runningNow.current = running;

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas) {
      return;
    }
    let teardown = (): void => undefined;
    const cancelWait = buildPointsWhenIdle((points) => {
      const created = createGlobe(canvas, { points, getScene: () => scene.current, reduced });
      globe.current = created;
      if (!created) {
        return;
      }
      // The page may have been paused, scrolled away or hidden while the globe was waiting.
      created.setActive(runningNow.current);
      const redraw = (): void => {
        created.redraw();
      };
      const dark = window.matchMedia("(prefers-color-scheme: dark)");
      dark.addEventListener("change", redraw);
      const classes = new MutationObserver(redraw);
      classes.observe(document.documentElement, { attributes: true, attributeFilter: ["class"] });
      setLive(true);
      teardown = () => {
        dark.removeEventListener("change", redraw);
        classes.disconnect();
        created.destroy();
        globe.current = null;
      };
    });
    return () => {
      cancelWait();
      teardown();
    };
  }, [canvasRef, reduced]);

  useEffect(() => {
    globe.current?.setActive(running);
  }, [running]);
  useEffect(() => {
    globe.current?.redraw();
  }, [player.scene]);
  return live;
}

export function HeroStage({ copy }: { readonly copy: HeroCopy }): React.ReactElement {
  const stageRef = useRef<HTMLDivElement>(null);
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const player = useHeroPlayer(stageRef);
  const globeLive = useGlobe(canvasRef, player);
  const scenes = sceneCopies(copy);
  const title = scenes.at(player.scene)?.title ?? "";
  const Scene = SCENE_VIEWS.at(player.scene) ?? FindScene;
  // The reveal mark sits on this root, so its class must never change after the page loads: React would replace the
  // whole attribute and drop the `rv-in` class, hiding the stage again. The paused class (it changes) is on the
  // `contents` wrapper below, which makes no box of its own.
  return (
    <div
      ref={stageRef}
      role="region"
      aria-label={copy.region}
      {...reveal("fade", 250)}
      className={`${css("hstage")} relative w-full overflow-hidden`}
    >
      <div className={`${player.running ? "" : css("paused")} contents`}>
        <div aria-hidden="true" className="pointer-events-none absolute inset-0">
          <canvas ref={canvasRef} className="absolute inset-0 block h-full w-full" />
          {!globeLive && <StaticGlobe />}
        </div>
        <div className="absolute top-10 right-4 left-4 flex justify-center">
          <span
            aria-live="polite"
            className="box-border inline-flex min-h-8 items-center gap-2 rounded-full border border-border bg-surface py-1.5 pr-3 pl-1.5 text-[13px] font-semibold"
          >
            <span className="rounded-full bg-accent-soft px-2 py-0.5 text-xs text-accent-text">
              {player.scene + 1} / {scenes.length}
            </span>
            {title}
          </span>
        </div>
        <Scene key={player.run} copy={copy} />
        <Controls
          copy={copy}
          scene={player.scene}
          run={player.run}
          playing={player.playing}
          onToggle={player.toggle}
          onGo={player.go}
        />
      </div>
    </div>
  );
}
