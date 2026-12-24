// ESLint flat config for the Next.js website.
// Mirrors the Go limits: complexity 10/15, functions ≤ 50 lines, no duplication, security checks, sorted imports.
// Run with the ESLint CLI (`eslint . --max-warnings=0`); `next lint` is deprecated in recent Next.js versions.

import { dirname } from "node:path";
import { fileURLToPath } from "node:url";

import { FlatCompat } from "@eslint/eslintrc";
import js from "@eslint/js";
import eslintComments from "@eslint-community/eslint-plugin-eslint-comments/configs";
import prettier from "eslint-config-prettier";
import security from "eslint-plugin-security";
import simpleImportSort from "eslint-plugin-simple-import-sort";
import sonarjs from "eslint-plugin-sonarjs";
import tseslint from "typescript-eslint";

// eslint-disable-next-line @typescript-eslint/no-unsafe-assignment, @typescript-eslint/no-unsafe-call -- this file is parsed under allowDefaultProject (below): TS's default inferred project has no type info for a .mjs file, so node:path/node:url come back untyped here even though they're real and correctly typed at runtime.
const __dirname = dirname(fileURLToPath(import.meta.url));
// eslint-disable-next-line @typescript-eslint/no-unsafe-assignment -- same default-project limitation as __dirname above.
const compat = new FlatCompat({ baseDirectory: __dirname });

// eslint-disable-next-line sonarjs/deprecation, @typescript-eslint/no-deprecated -- tseslint.config is deprecated in favor of ESLint core's defineConfig; switching composition functions is a separate, unrelated change from this work package's colour-rule and allowDefaultProject scope.
export default tseslint.config(
  {
    // scripts/__tests__/fixtures/** holds deliberately-violating fixtures
    // for check-colors.test.ts, check-locales.test.ts and the ESLint rules
    // below (colors-violation/, boundary-violation/) — a real build never
    // sees them, and `npm run lint` must stay clean, so they're excluded
    // here. The proof tests invoke the real `eslint` CLI directly with
    // `--no-ignore` on a specific fixture file instead.
    ignores: [
      ".next/**",
      "out/**",
      "node_modules/**",
      "src/generated/**",
      "next-env.d.ts",
      "scripts/__tests__/fixtures/**",
    ],
  },

  js.configs.recommended,
  // Only core-web-vitals: TypeScript rules come from typescript-eslint below.
  // Adding "next/typescript" too can register the @typescript-eslint plugin twice.
  ...compat.extends("next/core-web-vitals"),
  ...tseslint.configs.strictTypeChecked,
  ...tseslint.configs.stylisticTypeChecked,
  sonarjs.configs.recommended,
  security.configs.recommended,
  eslintComments.recommended,

  {
    languageOptions: {
      parserOptions: {
        // Neither file is matched by tsconfig.json's "**/*.ts" include
        // (eslint.config.mjs is .mjs; public/theme-init.js is a plain
        // script copied verbatim into the static export, not bundled or
        // compiled against this project), so the strict type-checked
        // rules would otherwise refuse to parse them. allowDefaultProject
        // covers both with non-type-checked parsing instead of silently
        // ignoring either file — the file that runs before first paint on
        // every visit is exactly the one you want linted (WP04 review).
        projectService: { allowDefaultProject: ["eslint.config.mjs", "lighthouserc.cjs", "public/theme-init.js"] },
        // eslint-disable-next-line @typescript-eslint/no-unsafe-assignment -- __dirname carries the default-project's untyped result from line 17; see the comment there.
        tsconfigRootDir: __dirname,
      },
    },
    linterOptions: { reportUnusedDisableDirectives: "error" },
    plugins: { "simple-import-sort": simpleImportSort },
    rules: {
      // Size and complexity (same limits as Go).
      complexity: ["error", 10],
      "sonarjs/cognitive-complexity": ["error", 15],
      "max-lines-per-function": ["error", { max: 50, skipBlankLines: true, skipComments: true }],
      "max-depth": ["error", 4],
      "max-params": ["error", 4],
      "max-lines": ["error", { max: 400, skipBlankLines: true, skipComments: true }],

      // Duplication (≈ dupl, goconst).
      "sonarjs/no-identical-functions": "error",
      "sonarjs/no-duplicate-string": ["error", { threshold: 3 }],

      // Correctness and clarity.
      eqeqeq: ["error", "always"],
      "no-console": ["error", { allow: ["warn", "error"] }],
      "@typescript-eslint/consistent-type-imports": "error",
      "@typescript-eslint/explicit-module-boundary-types": "error",
      "@typescript-eslint/no-explicit-any": "error",
      "@typescript-eslint/switch-exhaustiveness-check": "error",

      // Every eslint-disable must say why (≈ nolintlint).
      "@eslint-community/eslint-comments/require-description": ["error", { ignore: [] }],
      "@eslint-community/eslint-comments/no-unlimited-disable": "error",

      // Imports (≈ goimports).
      "simple-import-sort/imports": "error",
      "simple-import-sort/exports": "error",
    },
  },

  // React components: JSX makes functions longer; allow a bit more.
  {
    files: ["**/*.tsx"],
    rules: {
      "max-lines-per-function": ["error", { max: 80, skipBlankLines: true, skipComments: true }],
    },
  },

  // Tests: relax size, complexity and duplication (same as Go).
  {
    files: ["**/*.test.ts", "**/*.test.tsx", "**/*.spec.ts", "**/*.spec.tsx"],
    rules: {
      complexity: "off",
      "max-lines-per-function": "off",
      "max-lines": "off",
      "sonarjs/cognitive-complexity": "off",
      "sonarjs/no-duplicate-string": "off",
      "sonarjs/no-identical-functions": "off",
    },
  },

  // Colour rule (FR-054, web/AGENTS.md "All colors live in one file"):
  // flags colour literals in TS/TSX strings (hex, named colours, any
  // color function, or an arbitrary Tailwind colour class) everywhere
  // except the one generated file allowed to hold raw values. Mirrors
  // check-colors.ts's patterns and exemption list — do not widen either.
  // These rules cannot be disabled, not even with a reason.
  {
    // Matches any "src/" subtree, matching where check-colors.ts itself
    // scans by default. The leading "**/" also reaches the fixture pair
    // under scripts/__tests__/fixtures/{colors-violation,colors-clean}/src/
    // when a test invokes `eslint --no-ignore` on them directly (the
    // fixtures tree is otherwise excluded from `npm run lint` — see the
    // top-level ignores above). scripts/*.ts itself (not under a nested
    // src/) is tooling (e.g. check-colors.ts's own list of color names to
    // search FOR) and stays out of scope, same as check-colors.ts's own
    // default scan paths.
    files: ["**/src/**/*.{ts,tsx}"],
    ignores: ["src/styles/colors.generated.ts"],
    rules: {
      "no-restricted-syntax": [
        "error",
        {
          selector: "Literal[value=/#(?:[0-9a-fA-F]{3,4}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})\\b/]",
          message:
            "Hex color literal outside src/styles/colors.css. Use a CSS variable from colors.css (web/AGENTS.md).",
        },
        {
          selector: "Literal[value=/\\b(?:rgb|rgba|hsl|hsla|hwb|lab|lch|oklab|oklch|color-mix|color)\\(/i]",
          message:
            "Color function literal outside src/styles/colors.css. Use a CSS variable from colors.css (web/AGENTS.md).",
        },
        {
          selector:
            "Literal[value=/(?<![\\w-])(?:black|white|red|green|blue|yellow|orange|purple|pink|gray|grey|cyan|magenta|brown)(?![\\w-])/i]",
          message:
            "Named color literal outside src/styles/colors.css. Use a CSS variable from colors.css (web/AGENTS.md).",
        },
        {
          selector:
            "Literal[value=/\\b(?:bg|text|border|fill|stroke|ring|outline|shadow|from|via|to)-\\[(?:#|rgb|rgba|hsl|hsla|oklch|oklab)[^\\]]*\\]/]",
          message:
            "Arbitrary Tailwind color class outside src/styles/colors.css. Use a semantic utility mapped to a CSS variable (web/AGENTS.md).",
        },
      ],
    },
  },

  // Public/signed-in import boundary (C-004, plan.md's Structure
  // Decision): the public route group and its components must never be
  // able to reach job data, so FR-020/C-004 fail at build time rather
  // than only at review time. The paths are plan.md's Project Structure;
  // WP04/WP07 create the real directories. Both the "@/..." alias and a
  // relative import are blocked — a fixture pair under
  // scripts/__tests__/fixtures/boundary-violation/ proves it fires.
  {
    files: ["**/src/app/\\[locale\\]/(public)/**", "**/src/components/public/**"],
    rules: {
      "no-restricted-imports": [
        "error",
        {
          patterns: [
            {
              group: ["@/lib/queries", "@/lib/queries/*", "**/lib/queries", "**/lib/queries/*"],
              message:
                "A public page or component must not reach job data: src/lib/queries/ is signed-in-only. " +
                "Public pages may only read aggregates, from src/lib/country-stats/ (C-004). Country numbers reach the browser only " +
                "through live.ts, live-figures.ts and live-merge.ts (v1-64); company names and job text never do.",
            },
          ],
        },
      ],
    },
  },

  // Must be last: turns off rules that conflict with Prettier.
  prettier,
);
