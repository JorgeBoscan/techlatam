import localFont from "next/font/local";

// The design's four families, served from this repo (src/fonts/README.md lists each file's source and version).
// `next/font/local` only: no build or page may reach a third-party font host, and the strict policy keeps
// `font-src 'self'`. Each family sets one CSS variable on <html>; globals.css puts them first in --font-display,
// --font-sans, --font-serif and --font-mono.
const inter = localFont({
  src: "./inter/InterVariable.woff2",
  weight: "100 900", // the file is variable; the design uses 400, 500, 600 and 700
  variable: "--font-face-inter",
  display: "swap",
});

const spaceGrotesk = localFont({
  src: "./space-grotesk/SpaceGrotesk-Variable.woff2",
  weight: "300 700", // design: 500, 600, 700
  variable: "--font-face-space-grotesk",
  display: "swap",
});

// Optional heading face in the design (Main.dc.html `headings` prop); the default headings stay Space Grotesk, so
// it is not preloaded.
const fraunces = localFont({
  src: "./fraunces/Fraunces-Variable.woff2",
  weight: "100 900", // design: 600 and 700, optical size 9..144 (the `opsz` axis follows the font size)
  variable: "--font-face-fraunces",
  display: "swap",
  preload: false,
});

const jetBrainsMono = localFont({
  src: "./jetbrains-mono/JetBrainsMono-Medium.woff2",
  weight: "500",
  variable: "--font-face-jetbrains-mono",
  display: "swap",
});

/** Class names for `<html>`: they define the four `--font-face-*` variables. */
export const fontVariableClasses = [
  inter.variable,
  spaceGrotesk.variable,
  fraunces.variable,
  jetBrainsMono.variable,
].join(" ");
