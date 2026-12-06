import { defineConfig } from "vite-plus";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";
import laravel from "laravel-vite-plugin";

// Vite+ reads this file as both the Vite config and the home of the Vite+
// blocks (lint, fmt, test, ...). `vite` resolves to vite-plus-core via the
// override in package.json, so the plugins below share one Vite instance.
//
// The Go server serves the built assets from public/build: the Laravel plugin
// writes the manifest and versioned files that the `vite` template helper
// reads. In dev, `vp dev` serves the same entry and the page loads it through
// public/hot.
export default defineConfig(({ mode }) => ({
  plugins: [
    // Vitest resolves this config with command "serve", and laravel-vite-plugin
    // refuses to start the HMR server when CI is set. The tests render
    // components directly, so they do not need the manifest plugin at all;
    // keep it for `vp dev` and `vp build`.
    ...(mode === "test"
      ? []
      : [
          laravel({
            input: ["resources/js/main.tsx"],
            publicDirectory: "public",
            refresh: false,
            detectTls: false,
          }),
        ]),
    react(),
    tailwindcss(),
  ],
  resolve: {
    // shadcn components import `@/lib/utils`; tsconfig paths mirror this so
    // `tsc --noEmit` and the bundle resolve the same file.
    alias: { "@": new URL("./resources/js", import.meta.url).pathname },
  },
  server: {
    port: 5173,
  },
  test: {
    environment: "jsdom",
    // Tests live outside resources/js so the application tree stays free of
    // test files.
    include: ["tests/js/**/*.test.{ts,tsx}"],
    coverage: {
      provider: "v8",
      include: ["resources/js/**/*.{ts,tsx}"],
      // Text only: a JSON summary would land in coverage/ and be picked up by
      // the formatter on the next check.
      reporter: ["text"],
      thresholds: { lines: 100, functions: 100, statements: 100, branches: 100 },
    },
  },
  // vp check runs from the repository root, so keep the formatter on the
  // frontend and its config; docs and hand-written tooling configs are not
  // frontend sources.
  fmt: {
    ignorePatterns: [
      "docs/**",
      "README.md",
      "*.toml",
      "node_modules/**",
      "public/**",
      "storage/**",
    ],
  },
  // Without these, vp check lints dependency sources and reports thousands of
  // findings from node_modules that no change in this repo can fix.
  lint: {
    ignorePatterns: ["node_modules/**", "public/build/**", "coverage/**"],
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
}));
