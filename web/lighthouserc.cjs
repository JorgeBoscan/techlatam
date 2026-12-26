/// <reference types="node" />
// Lighthouse CI configuration. The port comes from LIGHTHOUSE_PORT (default 4460), so worktrees running
// `make lighthouse` at the same time do not collide, the same way E2E_PORT works for Playwright.
const port = process.env.LIGHTHOUSE_PORT ?? "4460";
const base = `http://127.0.0.1:${port}`;

module.exports = {
  ci: {
    collect: {
      startServerCommand: `node e2e/checks/static-server.ts out ${port}`,
      startServerReadyPattern: "serving",
      url: [
        `${base}/en.html`,
        `${base}/en/countries.html`,
        `${base}/en/quality.html`,
        `${base}/en/privacy.html`,
        `${base}/en/sources.html`,
        `${base}/en/tech-jobs/mexico.html`,
        `${base}/en/tech-jobs/mexico/design.html`,
      ],
      numberOfRuns: 3,
    },
    assert: {
      assertions: {
        "categories:performance": ["error", { minScore: 0.9 }],
        "categories:accessibility": ["error", { minScore: 0.95 }],
        "categories:seo": ["error", { minScore: 0.95 }],
      },
    },
    upload: {
      target: "filesystem",
      outputDir: ".lighthouseci",
    },
  },
};
