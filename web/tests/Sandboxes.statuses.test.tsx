import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";
import type { Sandbox } from "../src/api";

const { sandboxesMock } = vi.hoisted(() => ({ sandboxesMock: vi.fn() }));

vi.mock("../src/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../src/api")>();
  return { ...actual, api: { ...actual.api, sandboxes: sandboxesMock } };
});

import Sandboxes from "../src/views/Sandboxes";

function sandbox(status: string): Sandbox {
  return {
    name: `name-${status || "blank"}`,
    id: `id-${status}`,
    agent: "shell",
    status,
    last_used_at: "2026-11-16T22:13:35Z",
    mounts: [],
    workspaces: [],
    created_at: "2026-11-08T00:00:25Z",
  };
}

beforeEach(() => {
  const list = [
    sandbox("running"),
    sandbox("started"),
    sandbox("active"),
    sandbox("error"),
    sandbox("failed"),
    sandbox("stopped"),
    sandbox("paused"),
    sandbox("something-else"),
  ];
  sandboxesMock.mockReset().mockResolvedValue({
    sandboxes: list,
    count: list.length,
    fetchedAt: "2026-11-29T17:55:00Z",
  });
});

afterEach(cleanup);

describe("Sandboxes status tones", () => {
  it("maps each status family to its tone", async () => {
    render(<Sandboxes />);
    await screen.findByText("name-running");

    const ok = ["running", "started", "active"];
    const deny = ["error", "failed"];
    const muted = ["stopped", "paused"];

    for (const status of ok) {
      expect(screen.getByText(status).className).toContain("text-emerald-300");
    }
    for (const status of deny) {
      expect(screen.getByText(status).className).toContain("text-rose-300");
    }
    for (const status of muted) {
      expect(screen.getByText(status).className).toContain("text-slate-400");
    }
    expect(screen.getByText("something-else").className).toContain("text-sky-300");
  });
});
