import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

vi.mock("../src/App", () => ({ default: () => <p>app mounted</p> }));

describe("main bootstrap", () => {
  beforeEach(() => {
    vi.resetModules();
  });

  afterEach(() => {
    document.body.innerHTML = "";
    vi.resetModules();
  });

  it("mounts the app into #root", async () => {
    document.body.innerHTML = '<div id="root"></div>';

    await import("../src/main");

    await vi.waitFor(() => {
      expect(document.body.textContent).toContain("app mounted");
    });
  });

  it("fails loudly when #root is missing", async () => {
    document.body.innerHTML = "";

    await expect(import("../src/main")).rejects.toThrow("#root missing from index.html");
  });
});
