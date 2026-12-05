import type { Metadata } from "next";

/**
 * The favicon, the iOS home-screen icon and the web app manifest (docs/design/icons.md), served from `public/`. Both
 * root layouts (`/` and `/[locale]`) spread it into their metadata, so every page's head carries the same links.
 */
export const brandIcons = {
  icons: {
    icon: [
      { url: "/favicon.ico", sizes: "48x48" },
      { url: "/favicon.svg", type: "image/svg+xml" },
    ],
    apple: "/apple-touch-icon.png",
  },
  manifest: "/site.webmanifest",
} satisfies Pick<Metadata, "icons" | "manifest">;
