import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

vi.mock("@/pages/Dashboard", () => ({ default: () => <p>app mounted</p> }));

const PAGE = JSON.stringify({
  component: "Dashboard",
  props: { appName: "sbx-ui", uiVersion: "0.2.0" },
  url: "/",
  version: "",
});

describe("main bootstrap", () => {
  beforeEach(() => {
    vi.resetModules();
  });

  afterEach(() => {
    document.body.innerHTML = "";
    vi.resetModules();
  });

  it("mounts the Inertia page into #root", async () => {
    document.body.innerHTML =
      `<script data-page="root" type="application/json">${PAGE}</script>` + '<div id="root"></div>';

    await import("@/main");

    await vi.waitFor(() => {
      expect(document.body.textContent).toContain("app mounted");
    });
  });

  it("fails loudly when #root is missing", async () => {
    document.body.innerHTML = "";

    await expect(import("@/main")).rejects.toThrow("#root missing from index.html");
  });
});
