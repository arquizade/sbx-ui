import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";
import type { CreateEvent, Sandbox } from "../src/api";

const { sandboxesMock, createMock, runMock } = vi.hoisted(() => ({
  sandboxesMock: vi.fn(),
  createMock: vi.fn(),
  runMock: vi.fn(),
}));

vi.mock("../src/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../src/api")>();
  return {
    ...actual,
    api: {
      ...actual.api,
      sandboxes: sandboxesMock,
      createSandbox: createMock,
      runSandbox: runMock,
    },
  };
});

import Sandboxes from "../src/views/Sandboxes";

const SANDBOX: Sandbox = {
  name: "alpha",
  id: "id-alpha",
  agent: "shell",
  status: "running",
  last_used_at: "2026-11-16T22:13:35Z",
  mounts: [],
  workspaces: [],
  created_at: "2026-11-08T00:00:25Z",
};

function respond() {
  return Promise.resolve({
    sandboxes: [SANDBOX],
    count: 1,
    fetchedAt: "2026-11-29T17:55:00Z",
  });
}

beforeEach(() => {
  sandboxesMock.mockReset().mockImplementation(respond);
  createMock.mockReset();
  runMock.mockReset().mockResolvedValue({ ok: true, name: "alpha", action: "run" });
});

afterEach(cleanup);

async function openCreate() {
  render(<Sandboxes />);
  await screen.findByText("alpha");
  fireEvent.click(screen.getByRole("button", { name: "Create" }));
  return screen.getByRole("dialog", { name: "Create sandbox" });
}

describe("create sandbox dialog", () => {
  it("streams output, submits trimmed values and reloads", async () => {
    let finish: () => void = () => {};
    createMock.mockImplementation(
      (_req: unknown, onEvent: (event: CreateEvent) => void) =>
        new Promise<void>((resolve) => {
          onEvent({ type: "output", stream: "stdout", data: "creating\n" });
          onEvent({ type: "done", name: "demo" });
          finish = resolve;
        }),
    );

    await openCreate();
    fireEvent.change(screen.getByLabelText("Agent"), { target: { value: "claude" } });
    fireEvent.change(screen.getByLabelText("Sandbox name"), { target: { value: " demo " } });
    fireEvent.change(screen.getByLabelText("Workspace"), { target: { value: " /tmp/ws " } });
    fireEvent.click(screen.getByRole("button", { name: "Create sandbox" }));

    expect(createMock).toHaveBeenCalledWith(
      { agent: "claude", workspace: "/tmp/ws", name: "demo" },
      expect.any(Function),
    );
    expect(await screen.findByText("creating")).toBeTruthy();

    finish();
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(sandboxesMock).toHaveBeenCalledTimes(2);
  });

  it("sends empty optional fields", async () => {
    createMock.mockResolvedValue(undefined);
    await openCreate();

    fireEvent.click(screen.getByRole("button", { name: "Create sandbox" }));

    await waitFor(() =>
      expect(createMock).toHaveBeenCalledWith(
        { agent: "shell", workspace: "", name: "" },
        expect.any(Function),
      ),
    );
  });

  it("keeps the dialog open and shows a streamed error", async () => {
    createMock.mockImplementation(async (_req: unknown, onEvent: (event: CreateEvent) => void) => {
      onEvent({ type: "error", error: "agent does not exist" });
      throw new Error("agent does not exist");
    });

    await openCreate();
    fireEvent.click(screen.getByRole("button", { name: "Create sandbox" }));

    expect(await screen.findByText("agent does not exist")).toBeTruthy();
    expect(screen.getByRole("dialog")).toBeTruthy();
  });

  it("stringifies a non-Error rejection", async () => {
    createMock.mockRejectedValue("plain create failure");
    await openCreate();

    fireEvent.click(screen.getByRole("button", { name: "Create sandbox" }));
    expect(await screen.findByText("plain create failure")).toBeTruthy();
  });

  it("cancels without creating", async () => {
    await openCreate();
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(createMock).not.toHaveBeenCalled();
  });
});

describe("interactive run", () => {
  it("opens the terminal for a sandbox", async () => {
    render(<Sandboxes />);
    await screen.findByText("alpha");

    fireEvent.click(screen.getByRole("button", { name: "Run alpha" }));
    await waitFor(() => expect(runMock).toHaveBeenCalledWith("alpha"));
  });

  it("shows run failures for Error and non-Error rejections", async () => {
    runMock.mockRejectedValueOnce(new Error("terminal unavailable"));
    render(<Sandboxes />);
    await screen.findByText("alpha");

    fireEvent.click(screen.getByRole("button", { name: "Run alpha" }));
    expect(await screen.findByText("terminal unavailable")).toBeTruthy();

    runMock.mockRejectedValueOnce("plain run failure");
    fireEvent.click(screen.getByRole("button", { name: "Run alpha" }));
    expect(await screen.findByText("plain run failure")).toBeTruthy();
  });
});
