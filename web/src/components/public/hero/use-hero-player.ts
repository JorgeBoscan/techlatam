"use client";

import { type RefObject, useCallback, useEffect, useRef, useState, useSyncExternalStore } from "react";

import { REDUCED_SCENE, SCENE_IDS, SCENE_SECONDS } from "./scenes";

const TICK_MS = 200;
const TICKS_PER_SCENE = (SCENE_SECONDS * 1000) / TICK_MS;
const REDUCED_QUERY = "(prefers-reduced-motion: reduce)";

function subscribeReduced(onChange: () => void): () => void {
  const query = window.matchMedia(REDUCED_QUERY);
  query.addEventListener("change", onChange);
  return () => {
    query.removeEventListener("change", onChange);
  };
}

/** prefers-reduced-motion; false on the server and on the first client render, so hydration matches. */
function useReducedMotion(): boolean {
  return useSyncExternalStore(
    subscribeReduced,
    () => window.matchMedia(REDUCED_QUERY).matches,
    () => false,
  );
}

/** Whether `ref`'s element is on screen. True until the observer says otherwise (and where there is no observer). */
function useOnScreen(ref: RefObject<Element | null>): boolean {
  const [onScreen, setOnScreen] = useState(true);
  useEffect(() => {
    const el = ref.current;
    if (!el || typeof IntersectionObserver !== "function") {
      return;
    }
    const observer = new IntersectionObserver((entries) => {
      setOnScreen(entries.some((e) => e.isIntersecting));
    });
    observer.observe(el);
    return () => {
      observer.disconnect();
    };
  }, [ref]);
  return onScreen;
}

function useTabVisible(): boolean {
  const [visible, setVisible] = useState(true);
  useEffect(() => {
    const onChange = (): void => {
      setVisible(!document.hidden);
    };
    onChange();
    document.addEventListener("visibilitychange", onChange);
    return () => {
      document.removeEventListener("visibilitychange", onChange);
    };
  }, []);
  return visible;
}

export interface HeroPlayer {
  /** The scene shown, 0 to 4. */
  scene: number;
  /** Changes on every scene change, even to the same scene, so a scene's animations restart. */
  run: number;
  /** The play/pause button's state: the user's choice, or off under reduced motion. */
  playing: boolean;
  /** Playing, on screen and in a visible tab: the only time anything moves. */
  running: boolean;
  reduced: boolean;
  toggle: () => void;
  go: (scene: number) => void;
}

/**
 * The stage's clock: five scenes of SCENE_SECONDS each, in a loop. It stops when the user pauses,
 * when the stage is off screen and when the tab is hidden. Under reduced motion it starts on
 * REDUCED_SCENE, not playing.
 */
export function useHeroPlayer(stageRef: RefObject<Element | null>): HeroPlayer {
  const reduced = useReducedMotion();
  const [picked, setPicked] = useState<number | null>(null);
  const [choice, setChoice] = useState<boolean | null>(null);
  const [run, setRun] = useState(0);
  const ticks = useRef(0);
  const onScreen = useOnScreen(stageRef);
  const tabVisible = useTabVisible();
  const scene = picked ?? (reduced ? REDUCED_SCENE : 0);
  const playing = choice ?? !reduced;
  const running = playing && onScreen && tabVisible;

  const current = useRef(scene);
  current.current = scene;

  const go = useCallback((next: number) => {
    ticks.current = 0;
    current.current = next;
    setPicked(next);
    setRun((r) => r + 1);
  }, []);
  const toggle = useCallback(() => {
    setChoice(!playing);
  }, [playing]);

  useEffect(() => {
    if (!running) {
      return;
    }
    const id = setInterval(() => {
      ticks.current += 1;
      if (ticks.current >= TICKS_PER_SCENE) {
        go((current.current + 1) % SCENE_IDS.length);
      }
    }, TICK_MS);
    return () => {
      clearInterval(id);
    };
  }, [running, go]);

  return { scene, run, playing, running, reduced, toggle, go };
}
