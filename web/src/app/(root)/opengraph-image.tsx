// `/`'s sharing image (v0-40): the en one the landing has (`[locale]/(public)/opengraph-image.tsx`), built the same
// way, so a link preview of the bare address looks like a preview of `/en`.
import type { ImageResponse } from "next/og";

import OpengraphImage from "../[locale]/(public)/opengraph-image";

export const size = { width: 1200, height: 630 };
export const contentType = "image/png";
export const dynamic = "force-static";

export default function RootOpengraphImage(): Promise<ImageResponse> {
  return OpengraphImage({ params: Promise.resolve({ locale: "en" }) });
}
