import { defineConfig } from "vite-plus";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

// Vite+ reads this file as both the Vite config and the home of the Vite+
// blocks (lint, fmt, test, ...). `vite` resolves to vite-plus-core via the
// override in package.json, so the plugins below share one Vite instance.
//
// The Go server serves the built assets from web/dist. In dev we run this
// server instead and proxy the API so both modes hit the same absolute paths.
export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: {
    // shadcn components import `@/lib/utils`; tsconfig paths mirror this so
    // `tsc --noEmit` and the bundle resolve the same file.
    alias: { "@": new URL("./src", import.meta.url).pathname },
  },
  build: {
    // Built straight into the directory go:embed picks up, so the Go binary is
    // self-contained and no separate asset deploy exists.
    outDir: "../dist",
    emptyOutDir: true,
  },
  server: {
    port: 5173,
    proxy: {
      "/api": "http://127.0.0.1:8787",
    },
  },
  test: {
    environment: "jsdom",
    // Tests live outside src/ so the application tree stays free of test files.
    include: ["tests/**/*.test.{ts,tsx}"],
    coverage: {
      provider: "v8",
      include: ["src/**/*.{ts,tsx}"],
      // Text only: a JSON summary would land in coverage/ and be picked up by
      // the formatter on the next check.
      reporter: ["text"],
      thresholds: { lines: 100, functions: 100, statements: 100, branches: 100 },
    },
  },
  // Without these, vp check lints dependency sources and reports thousands of
  // findings from node_modules that no change in this repo can fix.
  lint: {
    ignorePatterns: ["node_modules/**", "dist/**", "coverage/**"],
    options: {
      typeAware: true,
      typeCheck: true,
    },
    // Oxlint has no eslint-plugin-security equivalent, so these are the
    // high-signal rules that cover the same ground: no runtime code
    // evaluation, no javascript: URLs, no raw HTML injection, no unsafe
    // window.opener exposure, no Object.prototype abuse.
    rules: {
      "no-eval": "error",
      "no-implied-eval": "error",
      "no-new-func": "error",
      "no-script-url": "error",
      "no-prototype-builtins": "error",
      "react/no-danger": "error",
      "react/jsx-no-target-blank": "error",
    },
  },
});
