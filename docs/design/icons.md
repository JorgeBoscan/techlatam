# Favicon and app icons

The mark: lowercase "tl" in Space Grotesk Bold (outlined, no font needed), "t" in `#F3F4F6` and "l" in the dark-theme accent `#34D399`, on `#14161A`. It echoes the wordmark ("Tech" + green "Latam") at icon size.

| File | Size | Use |
|---|---|---|
| `favicon.svg` | vector | Modern browsers (rounded tile) |
| `favicon.ico` | 16, 32, 48 | Older browsers, and the default `/favicon.ico` request |
| `apple-touch-icon.png` | 180 | iOS home screen (full-bleed; iOS rounds the corners) |
| `icon-192.png`, `icon-512.png` | 192, 512 | Android / PWA |
| `icon-maskable-512.png` | 512 | Android adaptive icon (mark kept inside the safe zone) |
| `site.webmanifest` | — | Lists the icons |

All seven files are at the root of `web/public/`, so they're served from the site root. They are copies of the brand artwork, byte for byte: never edit them here.

The root layouts (`src/app/(root)/layout.tsx` and `src/app/[locale]/layout.tsx`) spread `brandIcons` (`src/lib/seo/brand-icons.ts`) into their metadata, which writes:

```html
<link rel="icon" href="/favicon.ico" sizes="48x48">
<link rel="icon" href="/favicon.svg" type="image/svg+xml">
<link rel="apple-touch-icon" href="/apple-touch-icon.png">
<link rel="manifest" href="/site.webmanifest">
```

These icons are fixed brand artwork, so their colors are literal values: they must not change with the theme. `favicon.svg` is exempt from `check:colors` (that exact file only; see `web/AGENTS.md`). `favicon.svg` is the source for all the others: if the brand colors ever change, edit it and re-export the PNG and ICO sizes from it.

The Content Security Policy needs no change: icons are images (`img-src 'self'`) and the manifest falls back to `default-src 'self'`. `web/e2e/specs/icons.spec.ts` serves the export under the real policy and checks both, the files, the content types and the head links.
