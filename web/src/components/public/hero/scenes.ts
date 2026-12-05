import type { messages } from "@/i18n/dictionaries";

// The hero's five scenes and what they show, as data (docs/design/pages/Main.dc.html).
// The words are the `hero` namespace; the job-board names are proper nouns.

export type HeroCopy = ReturnType<typeof messages<"hero">>;

export const SCENE_IDS = ["find", "filter", "profile", "rank", "ask"] as const;
export type SceneId = (typeof SCENE_IDS)[number];

/** Each scene plays this long, then the next one starts; after the last, the first again. */
export const SCENE_SECONDS = 5;
/** Under prefers-reduced-motion the stage shows this scene (Rank, index 3) and does not play. */
export const REDUCED_SCENE = 3;

/** Source chips of the Find scene: job-board platforms, not jobs. The chip n pops in at 0.5 s + 0.3 s * n. */
export const SOURCE_CHIPS = ["Greenhouse", "Lever", "Ashby", "Get on Board", "Himalayas", "Remote OK"] as const;
export const chipDelay = (index: number): number => 0.5 + 0.3 * index;

/** Skill chips of the Profile scene, in order; chip n pops in at 1.3 s + 0.18 s * n. */
export const profileChips = (copy: HeroCopy): readonly string[] => {
  const p = copy.profile;
  return [p.backend, p.go, p.aws, p.senior, p.languages, p.country];
};
export const profileChipDelay = (index: number): number => 1.3 + 0.18 * index;

/** The score rings of the Rank scene: an example number, its ring offset (150.8 * (1 - score / 100)) and its delay. */
export const RANK_SCORES = {
  backend: { score: 82, offset: 27.1, delay: 0.5 },
  lead: { score: 79, offset: 31.7, delay: 0.9 },
} as const;

/** The five scenes' words in order: id, title (the counter pill, the button's label) and chapter label. */
export function sceneCopies(copy: HeroCopy): readonly { id: SceneId; title: string; label: string }[] {
  return [
    { id: "find", ...copy.scenes.find },
    { id: "filter", ...copy.scenes.filter },
    { id: "profile", ...copy.scenes.profile },
    { id: "rank", ...copy.scenes.rank },
    { id: "ask", ...copy.scenes.ask },
  ];
}
