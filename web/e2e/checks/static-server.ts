#!/usr/bin/env node
// Serves a Next.js static export (`out/`) over HTTP so Playwright and
// Lighthouse exercise the artifact that ships, never `next dev` (AGENTS.md
// "Static export only"). Built on node:http instead of an `http-server`/
// `serve` dependency: this WP may not add a dependency (WP01 owns the
// list), and a 40-line server is well inside what the standard library
// already does.

import { readFile, stat } from "node:fs/promises";
import { createServer } from "node:http";
import { extname, join, normalize } from "node:path";

const TEXT_PLAIN = "text/plain; charset=utf-8";

const MIME_TYPES: Record<string, string> = {
  ".html": "text/html; charset=utf-8",
  ".js": "text/javascript; charset=utf-8",
  ".mjs": "text/javascript; charset=utf-8",
  ".css": "text/css; charset=utf-8",
  ".json": "application/json; charset=utf-8",
  ".svg": "image/svg+xml",
  ".png": "image/png",
  ".ico": "image/x-icon",
  ".txt": TEXT_PLAIN,
  ".woff2": "font/woff2",
};

/** Resolves a request path to a file under root, trying the export's own `.html` and `index.html` fallbacks. */
async function resolveFile(root: string, requestPath: string): Promise<string | null> {
  const decoded = decodeURIComponent(requestPath.split("?")[0] ?? "/");
  // Strips any leading "../" so a request can never escape `root` (defence
  // in depth; this server only ever serves a build directory we created).
  const safePath = normalize(decoded).replace(/^(?:\.\.[/\\])+/, "");
  const candidates =
    safePath === "/" || safePath === "" ? ["index.html"] : [safePath, `${safePath}.html`, join(safePath, "index.html")];
  for (const candidate of candidates) {
    const full = join(root, candidate);
    try {
      // eslint-disable-next-line security/detect-non-literal-fs-filename -- full is built from `root` (a CLI arg this process trusts) plus a path normalized above to stay inside it.
      const info = await stat(full);
      if (info.isFile()) return full;
    } catch {
      // Not this candidate; try the next one.
    }
  }
  return null;
}

function startServer(root: string, port: number): void {
  const server = createServer((req, res) => {
    resolveFile(root, req.url ?? "/")
      .then(async (filePath) => {
        if (filePath === null) {
          // Serve the export's own 404.html when the build produced one,
          // so a 404-page spec sees the real body a host would serve
          // instead of this server's placeholder text.
          const notFoundPage = await resolveFile(root, "/404.html");
          if (notFoundPage !== null) {
            // eslint-disable-next-line security/detect-non-literal-fs-filename -- notFoundPage came from resolveFile, which only returns paths under root.
            const body = await readFile(notFoundPage);
            res.writeHead(404, { "Content-Type": MIME_TYPES[".html"] });
            res.end(body);
            return;
          }
          res.writeHead(404, { "Content-Type": TEXT_PLAIN });
          res.end("Not found");
          return;
        }
        // eslint-disable-next-line security/detect-non-literal-fs-filename -- filePath came from resolveFile, which only returns paths under root.
        const body = await readFile(filePath);
        res.writeHead(200, { "Content-Type": MIME_TYPES[extname(filePath)] ?? "application/octet-stream" });
        res.end(body);
      })
      .catch(() => {
        res.writeHead(500, { "Content-Type": TEXT_PLAIN });
        res.end("Internal error");
      });
  });
  server.listen(port, "127.0.0.1", () => {
    console.warn(`static-server: serving ${root} on http://127.0.0.1:${String(port)}`);
  });
}

const [, , rootArg, portArg] = process.argv;
if (!rootArg) {
  console.error("usage: node static-server.ts <root-dir> [port]");
  process.exitCode = 1;
} else {
  startServer(rootArg, Number(portArg ?? 4310));
}
