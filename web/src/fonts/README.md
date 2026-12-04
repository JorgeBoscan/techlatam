# Self-hosted fonts

The design's four families, committed so no build, test or page reaches a third-party font host (the Content Security
Policy keeps `font-src 'self'`). They are loaded with `next/font/local` in `fonts.ts`, never `next/font/google`.
Each folder holds the family's licence next to its file(s): SIL Open Font License 1.1.

| Family         | File                                        | Weights used                                                       | Source (official release)                                                                                                                              | Version |
| -------------- | ------------------------------------------- | ------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------ | ------- |
| Inter          | `inter/InterVariable.woff2`                 | 400, 500, 600, 700 (variable, 100 to 900)                          | https://github.com/rsms/inter/releases/download/v4.1/Inter-4.1.zip (`web/InterVariable.woff2`)                                                         | 4.1     |
| Space Grotesk  | `space-grotesk/SpaceGrotesk-Variable.woff2` | 500, 600, 700 (variable, 300 to 700)                               | https://github.com/floriankarsten/space-grotesk/releases/download/2.0.0/SpaceGrotesk-2.0.0.zip (`woff2/SpaceGrotesk[wght].woff2`)                      | 2.0.0   |
| Fraunces       | `fraunces/Fraunces-Variable.woff2`          | 600, 700; optical size 9 to 144 (variable: SOFT, WONK, opsz, wght) | https://github.com/undercasetype/Fraunces/releases/download/1.000/UnderCaseType_Fraunces_1.000.zip (`Fonts - Web/Fraunces[SOFT,WONK,opsz,wght].woff2`) | 1.000   |
| JetBrains Mono | `jetbrains-mono/JetBrainsMono-Medium.woff2` | 500                                                                | https://github.com/JetBrains/JetBrainsMono/releases/download/v2.304/JetBrainsMono-2.304.zip (`fonts/webfonts/JetBrainsMono-Medium.woff2`)              | 2.304   |

Licence files: Inter's release ships its licence as `LICENSE.txt` (the OFL text), kept here as `inter/OFL.txt`.
Fraunces' release zip has no licence file, so `fraunces/OFL.txt` is the `OFL.txt` at the same tag in the
repository (https://raw.githubusercontent.com/undercasetype/Fraunces/1.000/OFL.txt). Space Grotesk and JetBrains Mono
ship their `OFL.txt` in the release.

Files are unmodified. Fraunces is declared for the design's optional serif headings; the default headings are Space
Grotesk, so it is not preloaded.
