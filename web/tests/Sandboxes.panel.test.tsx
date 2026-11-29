import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";
import type { Sandbox } from "../src/api";

const { sandboxesMock } = vi.hoisted(() => ({ sandboxesMock: vi.fn() }));

vi.mock("../src/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../src/api")>();
  return { ...actual, api: { ...actual.api, sandboxes: sandboxesMock } };
});

import Sandboxes from "../src/views/Sandboxes";

const LIST: Sandbox[] = [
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
    id: "",
    agent: "",
    status: "",
    last_used_at: "",
    mounts: [],
    workspaces: [],
    created_at: "",
  } as unknown as Sandbox,
];

function respond() {
  return Promise.resolve({
    sandboxes: LIST,
    count: LIST.length,
    fetchedAt: "2026-11-29T17:55:00Z",
  });
}

beforeEach(() => {
  sandboxesMock.mockReset().mockImplementation(respond);
});

afterEach(cleanup);

describe("Sandbox details panel", () => {
  it("opens from a row click, shows full paths and closes", async () => {
    render(<Sandboxes />);
    await screen.findByText("alpha");

    fireEvent.click(screen.getByText("alpha"));

    const dialog = screen.getByRole("dialog", { name: "alpha details" });
    expect(within(dialog).getByText("Sandbox details")).toBeTruthy();
    expect(within(dialog).getByText("/work/alpha-ws")).toBeTruthy();
    expect(within(dialog).getByText("/a:/a")).toBeTruthy();
    expect(within(dialog).getByText("id-alpha")).toBeTruthy();

    fireEvent.click(within(dialog).getByRole("button", { name: "Close details" }));
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("opens from the info icon and shows placeholders for empty fields", async () => {
    render(<Sandboxes />);
    await screen.findByText("beta");

    fireEvent.click(screen.getByRole("button", { name: "Info about beta" }));

    const dialog = screen.getByRole("dialog", { name: "beta details" });
    expect(within(dialog).getByText("unknown")).toBeTruthy();
    // Agent, ID, both timestamps, workspaces and mounts all fall back to an em dash.
    expect(within(dialog).getAllByText("—").length).toBe(6);

    fireEvent.click(screen.getByTestId("drawer-backdrop"));
    expect(screen.queryByRole("dialog")).toBeNull();
  });
});
