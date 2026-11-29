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

const __dirname = dirname(fileURLToPath(import.meta.url));
const compat = new FlatCompat({ baseDirectory: __dirname });

export default tseslint.config(
  {
    ignores: [".next/**", "out/**", "node_modules/**", "src/generated/**", "next-env.d.ts"],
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
      parserOptions: { projectService: true, tsconfigRootDir: __dirname },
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

  // Must be last: turns off rules that conflict with Prettier.
  prettier,
);
