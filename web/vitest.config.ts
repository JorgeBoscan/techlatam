import { fileURLToPath } from "node:url";

import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";

// One test runner for the whole web/ tree (T002). `globals: false` keeps
// describe/it/expect as explicit imports, since the strict ESLint
// configuration flags implicit globals.
export default defineConfig({
  plugins: [react()],
  test: {
    environment: "jsdom",
    globals: false,
    setupFiles: ["./vitest.setup.ts"],
    include: ["src/**/*.test.{ts,tsx}", "scripts/**/*.test.ts"],
    // WP04 rewrote check-locales.test.ts for Vitest (describe/it/expect),
    // for the namespaced locale layout — the exclude that used to live
    // here, for the old node:test version, is gone.
    exclude: ["**/node_modules/**"],
  },
  resolve: {
    alias: {
      "@": fileURLToPath(new URL("./src", import.meta.url)),
    },
  },
});
