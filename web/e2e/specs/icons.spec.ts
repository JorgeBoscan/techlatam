// The favicon and app icons (docs/design/icons.md): served from the static export's root, linked from every page's
// head, and allowed by the site's real Content-Security-Policy (the one static-server.ts reads from the infra module).
import { expect, test } from "@playwright/test";

const ASSETS: readonly (readonly [path: string, contentType: RegExp])[] = [
  ["/favicon.ico", /^image\/(x-icon|vnd\.microsoft\.icon)/],
  ["/favicon.svg", /^image\/svg\+xml/],
  ["/apple-touch-icon.png", /^image\/png/],
  ["/icon-192.png", /^image\/png/],
  ["/icon-512.png", /^image\/png/],
  ["/icon-maskable-512.png", /^image\/png/],
  ["/site.webmanifest", /^application\/(manifest\+json|json)/],
];

for (const [path, contentType] of ASSETS) {
  test(`${path} is served from the static export with a 200 and the right content type`, async ({ request }) => {
    const response = await request.get(path);
    expect(response.status()).toBe(200);
    expect(response.headers()["content-type"]).toMatch(contentType);
    expect((await response.body()).byteLength).toBeGreaterThan(0);
  });
}

test("the manifest lists the three PNG icons, each of which exists", async ({ request }) => {
  const manifest = (await (await request.get("/site.webmanifest")).json()) as { icons: { src: string }[] };
  expect(manifest.icons.map((icon) => icon.src)).toEqual(["/icon-192.png", "/icon-512.png", "/icon-maskable-512.png"]);
  for (const icon of manifest.icons) expect((await request.get(icon.src)).status()).toBe(200);
});

for (const path of ["/", "/en", "/es/faq", "/pt/sign-in"]) {
  test(`the head of ${path} carries the icon, apple-touch-icon and manifest links`, async ({ request }) => {
    const html = await (await request.get(path)).text();
    const links = [...html.matchAll(/<link[^>]*>/g)].map((m) => m[0]);
    const has = (rel: string, href: string): boolean =>
      links.some((tag) => tag.includes(`rel="${rel}"`) && tag.includes(`href="${href}"`));
    expect(has("icon", "/favicon.ico"), "favicon.ico").toBe(true);
    expect(has("icon", "/favicon.svg"), "favicon.svg").toBe(true);
    expect(has("apple-touch-icon", "/apple-touch-icon.png"), "apple-touch-icon").toBe(true);
    expect(has("manifest", "/site.webmanifest"), "manifest").toBe(true);
  });
}

/** The directive that governs a fetch type: its own, else `default-src`. */
function sources(csp: string, directive: string): string[] {
  const find = (name: string): string[] | undefined =>
    csp
      .split(";")
      .map((part) => part.trim().split(/\s+/))
      .find((parts) => parts[0] === name)
      ?.slice(1);
  return find(directive) ?? find("default-src") ?? [];
}

test("the Content-Security-Policy allows the icons and the manifest, with no third-party host", async ({
  request,
  page,
}) => {
  const csp = (await request.get("/site.webmanifest")).headers()["content-security-policy"] ?? "";
  expect(csp).not.toBe("");
  // A manifest is governed by `manifest-src`, falling back to `default-src`; an icon by `img-src`.
  expect(sources(csp, "manifest-src")).toContain("'self'");
  expect(sources(csp, "img-src")).toContain("'self'");
  expect(sources(csp, "manifest-src").filter((s) => s.startsWith("http"))).toEqual([]);

  // In the browser: the icon loads as an image under that policy, and no violation is reported while it does.
  await page.goto("/en");
  const result = await page.evaluate(
    () =>
      new Promise<{ loaded: boolean; violations: string[] }>((resolve) => {
        const violations: string[] = [];
        document.addEventListener("securitypolicyviolation", (event) => violations.push(event.violatedDirective));
        const img = new Image();
        img.onload = () => {
          resolve({ loaded: true, violations });
        };
        img.onerror = () => {
          resolve({ loaded: false, violations });
        };
        img.src = "/favicon.svg";
      }),
  );
  expect(result).toEqual({ loaded: true, violations: [] });
});
