import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";
import type { Sandbox } from "../src/api";

const { sandboxesMock } = vi.hoisted(() => ({ sandboxesMock: vi.fn() }));

vi.mock("../src/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../src/api")>();
  return { ...actual, api: { ...actual.api, sandboxes: sandboxesMock } };
});

import Sandboxes from "../src/views/Sandboxes";

const SANDBOXES: Sandbox[] = [
  {
    name: "alpha",
    id: "id-alpha",
    agent: "shell",
    status: "running",
    last_used_at: "2026-11-16T22:13:35Z",
    mounts: ["/a:/a"],
    workspaces: ["/work/alpha-ws"],
    created_at: "2026-11-08T00:00:25Z",
  },
  {
    name: "beta",
    id: "id-beta",
    agent: "claude",
    status: "failed",
    last_used_at: "2026-11-16T22:13:35Z",
    mounts: [],
    workspaces: [],
    created_at: "2026-11-08T00:00:25Z",
  },
  {
    name: "gamma",
    id: "id-gamma",
    agent: "",
    status: "paused",
    last_used_at: "2026-11-16T22:13:35Z",
    mounts: [],
    workspaces: [],
    created_at: "2026-11-08T00:00:25Z",
  },
  {
    // No id, no status and no mounts array: exercises the fallbacks.
    name: "delta",
    id: "",
    agent: "shell",
    status: "",
    last_used_at: "",
    workspaces: [],
    created_at: "",
  } as unknown as Sandbox,
];

function respond(list: Sandbox[]) {
  return Promise.resolve({
    sandboxes: list,
    count: list.length,
    fetchedAt: "2026-11-29T17:55:00Z",
  });
}

beforeEach(() => {
  sandboxesMock.mockReset();
  sandboxesMock.mockImplementation(() => respond(SANDBOXES));
});

afterEach(cleanup);

describe("Sandboxes view", () => {
  it("renders rows with status tones, workspace names and fallbacks", async () => {
    render(<Sandboxes />);

    expect(await screen.findByText("alpha")).toBeTruthy();
    expect(screen.getByText(/4 total · 1 running/)).toBeTruthy();

    // Workspace paths render as basenames, not full paths.
    expect(screen.getByText("alpha-ws")).toBeTruthy();
    // Empty agent and status fall back to placeholders.
    expect(screen.getByText("unknown")).toBeTruthy();
    // A sandbox with no workspaces gets an em dash, not an empty cell.
    expect(screen.getAllByText("—").length).toBeGreaterThan(0);

    expect(screen.getByText("running")).toBeTruthy();
    expect(screen.getByText("failed")).toBeTruthy();
    expect(screen.getByText("paused")).toBeTruthy();
  });

  it("switches to the running tone classes", async () => {
    render(<Sandboxes />);
    const running = await screen.findByText("running");
    expect(running.className).toContain("text-emerald-300");

    const failed = screen.getByText("failed");
    expect(failed.className).toContain("text-rose-300");

    const paused = screen.getByText("paused");
    expect(paused.className).toContain("text-slate-400");

    const unknown = screen.getByText("unknown");
    expect(unknown.className).toContain("text-sky-300");
  });

  it("filters by name, agent, status and workspace", async () => {
    render(<Sandboxes />);
    await screen.findByText("alpha");

    const filter = screen.getByPlaceholderText("Filter sandboxes…");

    fireEvent.change(filter, { target: { value: "beta" } });
    expect(screen.getByText("beta")).toBeTruthy();
    expect(screen.queryByText("alpha")).toBeNull();

    fireEvent.change(filter, { target: { value: "claude" } });
    expect(screen.getByText("beta")).toBeTruthy();
    expect(screen.queryByText("gamma")).toBeNull();

    fireEvent.change(filter, { target: { value: "work" } });
    expect(screen.getByText("alpha")).toBeTruthy();
    expect(screen.queryByText("beta")).toBeNull();
  });

  it("reports when the filter matches nothing", async () => {
    render(<Sandboxes />);
    await screen.findByText("alpha");

    fireEvent.change(screen.getByPlaceholderText("Filter sandboxes…"), {
      target: { value: "zzzz" },
    });

    expect(screen.getByText("No sandbox matches this filter.")).toBeTruthy();
  });

  it("encourages creating the first sandbox", async () => {
    sandboxesMock.mockImplementation(() => respond([]));

    render(<Sandboxes />);

    expect(await screen.findByText(/No sandboxes yet/)).toBeTruthy();
  });

  it("shows an error box and retries", async () => {
    sandboxesMock.mockReset();
    sandboxesMock
      .mockRejectedValueOnce(new Error("sbx ls failed"))
      .mockImplementation(() => respond(SANDBOXES));

    render(<Sandboxes />);

    expect(await screen.findByText("sbx ls failed")).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "Retry" }));

    await waitFor(() => expect(screen.getByText("alpha")).toBeTruthy());
    expect(sandboxesMock).toHaveBeenCalledTimes(2);
  });
});
