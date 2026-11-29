import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";
import type { Sandbox } from "../src/api";

const { sandboxesMock, startMock, stopMock, removeMock, execMock } = vi.hoisted(() => ({
  sandboxesMock: vi.fn(),
  startMock: vi.fn(),
  stopMock: vi.fn(),
  removeMock: vi.fn(),
  execMock: vi.fn(),
}));

vi.mock("../src/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../src/api")>();
  return {
    ...actual,
    api: {
      ...actual.api,
      sandboxes: sandboxesMock,
      startSandbox: startMock,
      stopSandbox: stopMock,
      removeSandbox: removeMock,
      execSandbox: execMock,
    },
  };
});

import Sandboxes from "../src/views/Sandboxes";

function sandbox(name: string, status: string): Sandbox {
  return {
    name,
    id: `id-${name}`,
    agent: "shell",
    status,
    last_used_at: "2026-11-16T22:13:35Z",
    mounts: [],
    workspaces: [],
    created_at: "2026-11-08T00:00:25Z",
  };
}

const LIST = [sandbox("alpha", "running"), sandbox("beta", "stopped")];

function respond() {
  return Promise.resolve({
    sandboxes: LIST,
    count: LIST.length,
    fetchedAt: "2026-11-29T17:55:00Z",
  });
}

beforeEach(() => {
  sandboxesMock.mockReset().mockImplementation(respond);
  startMock.mockReset().mockResolvedValue({ ok: true, name: "beta", action: "start" });
  stopMock.mockReset().mockResolvedValue({ ok: true, name: "alpha", action: "stop" });
  removeMock.mockReset().mockResolvedValue({ ok: true, name: "alpha", action: "remove" });
  execMock.mockReset().mockResolvedValue({ ok: true, name: "beta", action: "exec" });
});

afterEach(cleanup);

describe("Sandboxes lifecycle actions", () => {
  it("offers Start for a stopped sandbox and a red Stop for a running one", async () => {
    render(<Sandboxes />);
    await screen.findByText("beta");

    expect(screen.getByRole("button", { name: "Start beta" })).toBeTruthy();
    const stop = screen.getByRole("button", { name: "Stop alpha" });
    expect(stop).toBeTruthy();
    expect(stop.className).toContain("text-rose-200");
    expect(screen.queryByRole("button", { name: "Stop beta" })).toBeNull();
  });

  it("asks for confirmation and cancels without calling the API", async () => {
    render(<Sandboxes />);
    await screen.findByText("beta");

    fireEvent.click(screen.getByRole("button", { name: "Start beta" }));

    expect(screen.getByRole("dialog")).toBeTruthy();
    expect(screen.getByText("Start beta?")).toBeTruthy();
    expect(screen.getByText(/sbx run --detach/)).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));

    expect(screen.queryByRole("dialog")).toBeNull();
    expect(startMock).not.toHaveBeenCalled();
  });

  it("starts the sandbox after confirmation and refetches the list", async () => {
    render(<Sandboxes />);
    await screen.findByText("beta");

    fireEvent.click(screen.getByRole("button", { name: "Start beta" }));
    fireEvent.click(screen.getByRole("button", { name: "Start" }));

    await waitFor(() => expect(startMock).toHaveBeenCalledWith("beta"));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(sandboxesMock).toHaveBeenCalledTimes(2);
  });

  it("shows progress and disables the buttons while the command runs", async () => {
    let finish: (value: unknown) => void = () => {};
    startMock.mockImplementation(
      () =>
        new Promise((resolve) => {
          finish = resolve;
        }),
    );

    render(<Sandboxes />);
    await screen.findByText("beta");

    fireEvent.click(screen.getByRole("button", { name: "Start beta" }));
    fireEvent.click(screen.getByRole("button", { name: "Start" }));

    const busy = await screen.findByRole("button", { name: "Starting…" });
    expect((busy as HTMLButtonElement).disabled).toBe(true);
    expect((screen.getByRole("button", { name: "Cancel" }) as HTMLButtonElement).disabled).toBe(
      true,
    );

    finish({ ok: true, name: "beta", action: "start" });
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });

  it("stops the sandbox after confirmation", async () => {
    render(<Sandboxes />);
    await screen.findByText("alpha");

    fireEvent.click(screen.getByRole("button", { name: "Stop alpha" }));

    expect(screen.getByText("Stop alpha?")).toBeTruthy();
    expect(screen.getByText(/without removing it/)).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "Stop" }));

    await waitFor(() => expect(stopMock).toHaveBeenCalledWith("alpha"));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });

  it("removes the sandbox after confirmation", async () => {
    render(<Sandboxes />);
    await screen.findByText("alpha");

    fireEvent.click(screen.getByRole("button", { name: "Remove alpha" }));

    expect(screen.getByText("Remove alpha?")).toBeTruthy();
    expect(screen.getByText(/cannot be undone/)).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "Remove" }));

    await waitFor(() => expect(removeMock).toHaveBeenCalledWith("alpha"));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(sandboxesMock).toHaveBeenCalledTimes(2);
  });

  it("keeps the dialog open and shows a failed command", async () => {
    startMock.mockRejectedValue(new Error("sbx run failed: sandbox is broken"));

    render(<Sandboxes />);
    await screen.findByText("beta");

    fireEvent.click(screen.getByRole("button", { name: "Start beta" }));
    fireEvent.click(screen.getByRole("button", { name: "Start" }));

    expect(await screen.findByText("sbx run failed: sandbox is broken")).toBeTruthy();
    expect(screen.getByRole("dialog")).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("stringifies a non-Error rejection", async () => {
    startMock.mockRejectedValue("plain string failure");

    render(<Sandboxes />);
    await screen.findByText("beta");

    fireEvent.click(screen.getByRole("button", { name: "Start beta" }));
    fireEvent.click(screen.getByRole("button", { name: "Start" }));

    expect(await screen.findByText("plain string failure")).toBeTruthy();
  });

  it("opens the terminal from Exec without a dialog", async () => {
    render(<Sandboxes />);
    await screen.findByText("beta");

    fireEvent.click(screen.getByRole("button", { name: "Exec beta" }));

    await waitFor(() => expect(execMock).toHaveBeenCalledWith("beta"));
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("disables Exec while the terminal is opening", async () => {
    let finish: (value: unknown) => void = () => {};
    execMock.mockImplementation(
      () =>
        new Promise((resolve) => {
          finish = resolve;
        }),
    );

    render(<Sandboxes />);
    await screen.findByText("beta");

    fireEvent.click(screen.getByRole("button", { name: "Exec beta" }));

    const busy = screen.getByRole("button", { name: "Exec beta" });
    await waitFor(() => expect(busy.textContent).toContain("Opening…"));
    expect((busy as HTMLButtonElement).disabled).toBe(true);

    finish({ ok: true, name: "beta", action: "exec" });
    await waitFor(() => expect(busy.textContent).toContain("Exec"));
  });

  it("shows why the terminal could not be opened", async () => {
    execMock.mockRejectedValue(new Error("osascript: Not authorized to send Apple events"));

    render(<Sandboxes />);
    await screen.findByText("beta");

    fireEvent.click(screen.getByRole("button", { name: "Exec beta" }));

    expect(await screen.findByText("Terminal failed")).toBeTruthy();
    expect(screen.getByText(/Not authorized/)).toBeTruthy();
  });

  it("stringifies a non-Error terminal rejection", async () => {
    execMock.mockRejectedValue("no terminal here");

    render(<Sandboxes />);
    await screen.findByText("beta");

    fireEvent.click(screen.getByRole("button", { name: "Exec beta" }));

    expect(await screen.findByText("no terminal here")).toBeTruthy();
  });
});
