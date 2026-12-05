// T056: a build-time Open Graph image per locale, generated with
// `next/og`'s `ImageResponse` — `output: "export"` means there is no
// image server at runtime (`images.unoptimized` in next.config.ts), so
// this is the one option that fits a static export at all.
//
// One per locale (3 total), not one per page: T056 step 4 allows "one
// per page *type* per locale" when build time becomes a problem, and
// this repo's public pages are themselves mostly chrome around the
// same wordmark treatment — a per-page image would mean re-reading
// each page's own title string here (duplicating T053's copy) for a
// visual difference that's just a few words of subtitle text. One
// generic, on-brand image per locale is both the simplest version that
// satisfies "a sharing preview per page" (every page gets one; they
// just share the three locale variants) and the one Next generates
// for free for every route under this segment via file-convention
// inheritance — no per-route wiring needed in `lib/seo/metadata.ts` at
// all.
//
// Colours come from `colors.generated.ts` (web/AGENTS.md's own named
// exception for this exact file) — never a literal hex value, which
// `npm run check:colors` would reject.
//
// No custom font file: the display font (Space Grotesk) isn't
// self-hosted yet (T056's edge case — flagged, not worked around here).
// `ImageResponse`'s renderer falls back to its built-in sans-serif when
// no `fonts` option is given, which is a system font for this purpose.
import { ImageResponse } from "next/og";

import { isSupportedLocale, type Locale, SUPPORTED_LOCALES } from "@/i18n/locales";
import { lightColors } from "@/styles/colors.generated";

export const dynamicParams = false;

export function generateStaticParams(): { locale: Locale }[] {
  return SUPPORTED_LOCALES.map((locale) => ({ locale }));
}

export const size = { width: 1200, height: 630 };
export const contentType = "image/png";

const TAGLINE: Record<Locale, string> = {
  en: "Tech jobs you can actually take from Latin America",
  es: "Empleos de tecnología que realmente puedes conseguir desde Latinoamérica",
  pt: "Vagas de tecnologia que você realmente pode conseguir a partir da América Latina",
};

export default async function OpengraphImage({
  params,
}: {
  params: Promise<{ locale: string }>;
}): Promise<ImageResponse> {
  const { locale: rawLocale } = await params;
  const locale: Locale = isSupportedLocale(rawLocale) ? rawLocale : "en";

  return new ImageResponse(
    <div
      style={{
        width: "100%",
        height: "100%",
        display: "flex",
        flexDirection: "column",
        justifyContent: "center",
        alignItems: "center",
        gap: 24,
        backgroundColor: lightColors["color-bg"],
        padding: 80,
      }}
    >
      <div style={{ display: "flex", fontSize: 96, fontWeight: 700 }}>
        <span style={{ color: lightColors["color-text"] }}>tech</span>
        <span style={{ color: lightColors["color-accent-text"] }}>latam</span>
      </div>
      <div
        style={{ display: "flex", fontSize: 36, color: lightColors["color-muted"], textAlign: "center", maxWidth: 900 }}
      >
        {/* eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union, never external input. */}
        {TAGLINE[locale]}
      </div>
    </div>,
    { ...size },
  );
}
