# Hero animation (landing page)

The animated demo in the landing page's hero: a WebGL globe with Latin America highlighted and job routes flying in, plus a 5-scene "movie" of how TechLatam works. Extracted from `../pages/Main.dc.html`, where it's the hero section.

| File | What it is |
|---|---|
| `index.html` | The animation, runnable on its own: open it in a browser. The original design code unchanged (WebGL globe, shaders, scenes, controls), plus a small adapter so it runs outside the design tool. A theme button at the bottom right switches light/dark. |
| `frames/` | One still per scene, desktop (1440 px) and phone (390 px, 2x), light and dark: `<device>-<theme>-scene<N>.png`. |

## Scenes (5 s each, looping)
1. **Find** — "Jobs from company boards": globe turning, routes from the US and Europe to LATAM cities, source chips (via Greenhouse, Lever, Ashby…).
2. **Filter** — "Only jobs you can take": zoom into South America, other land dims; a card shows eligible jobs and one "US only" job struck through.
3. **Profile** — "Your profile, not your CV": globe fades back; CV.pdf with contact details struck through becomes a profile with skill chips.
4. **Rank** — "Ranked for you every day": a "Today" card with score rings and the score breakdown.
5. **Ask** — "Ask your AI assistant": a chat with the assistant listing new matches.

## Behavior to keep when porting
- Pause/play button and clickable scene steps (Find, Filter, Profile, Rank, Ask) with a progress bar per scene.
- Stops when the tab is hidden or the animation is off screen; resumes when visible again.
- `prefers-reduced-motion`: no animation; shows scene 4 (Rank) still.
- No WebGL: shows a static globe image instead (the `glFailed` branch in the source).
- The globe keeps its proportions on any screen size (aspect correction in the shader); it follows the pointer slightly.
- Colors come from the theme: in the app, map the literal values here to the variables in `web/src/styles/colors.css` (this file is a design reference, so it may contain color literals; the app may not).

## How to use it
- Port it to a React component in `web/` (a `<canvas>` with the globe code in an effect, the scenes as normal components). Don't ship this file.
- When this folder, the frames and `../pages/Main.dc.html` disagree, the page source wins.
