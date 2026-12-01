import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

const { statusMock } = vi.hoisted(() => ({ statusMock: vi.fn() }));

vi.mock("../src/api", () => ({
  api: { status: statusMock },
  // App only needs the short form for display.
  shortVersion: (banner?: string) => (banner ? banner.replace("sbx version ", "") : ""),
}));

vi.mock("../src/views/Sandboxes", () => ({ default: () => <p>sandboxes view</p> }));
vi.mock("../src/views/Policy", () => ({ default: () => <p>policy view</p> }));
vi.mock("../src/views/Approvals", () => ({ default: () => <p>approvals view</p> }));
vi.mock("../src/views/Activity", () => ({ default: () => <p>activity view</p> }));
vi.mock("../src/views/Settings", () => ({ default: () => <p>settings view</p> }));

import App from "../src/App";

const CONNECTED = {
  ok: true,
  uiVersion: "0.1.0",
  version: "sbx version v0.54.1 3df896d",
  binary: "sbx",
  cloud: true,
  settingsPath: "/tmp/sbx-ui/settings.json",
  checkedAt: "2026-11-29T17:55:00Z",
};

beforeEach(() => {
  statusMock.mockReset();
  statusMock.mockResolvedValue(CONNECTED);
});

afterEach(cleanup);

describe("App shell", () => {
  it("shows a checking badge while the first status call is pending", () => {
    statusMock.mockReturnValue(new Promise(() => {}));

    render(<App />);

    expect(screen.getByText("checking cli")).toBeTruthy();
    expect(screen.queryByText("connected")).toBeNull();
  });

  it("renders the connected header, version chip, cloud badge and footer", async () => {
    render(<App />);

    expect(await screen.findByText("connected")).toBeTruthy();
    expect(screen.getByText("v0.1.0")).toBeTruthy();
    expect(screen.getByText("sbx v0.54.1 3df896d")).toBeTruthy();
    expect(screen.getByText("cloud")).toBeTruthy();
    expect(screen.getByText(/^checked /)).toBeTruthy();
    expect(screen.getByText("/tmp/sbx-ui/settings.json")).toBeTruthy();
  });

  it("hides the optional header parts when the server omits them", async () => {
    statusMock.mockResolvedValue({
      ok: true,
      uiVersion: "",
      binary: "sbx",
      cloud: false,
      settingsPath: "",
      checkedAt: "",
    });

    render(<App />);

    expect(await screen.findByText("connected")).toBeTruthy();
    expect(screen.queryByText("cloud")).toBeNull();
    expect(screen.queryByText(/^checked /)).toBeNull();
    expect(screen.queryByText("v0.1.0")).toBeNull();
  });

  it("explains a missing binary and points at Settings", async () => {
    statusMock.mockResolvedValue({
      ok: false,
      uiVersion: "0.1.0",
      binary: "sbx",
      cloud: false,
      settingsPath: "/c/settings.json",
      checkedAt: "2026-11-29T17:55:00Z",
      error: "exec: sbx: executable file not found",
      kind: "not-installed",
    });

    render(<App />);

    expect(await screen.findByText("sbx binary not found")).toBeTruthy();
    expect(screen.getByText(/set the correct path under Settings/)).toBeTruthy();
    expect(screen.getByText("cli unavailable")).toBeTruthy();
  });

  it("reports an unresponsive CLI without the Settings hint", async () => {
    statusMock.mockResolvedValue({
      ok: false,
      uiVersion: "0.1.0",
      binary: "sbx",
      cloud: false,
      settingsPath: "/c/settings.json",
      checkedAt: "2026-11-29T17:55:00Z",
      error: "context deadline exceeded",
      kind: "timeout",
    });

    render(<App />);

    expect(await screen.findByText("sbx is not responding")).toBeTruthy();
    expect(screen.queryByText(/set the correct path under Settings/)).toBeNull();
  });

  it("refetches status when Refresh is clicked", async () => {
    render(<App />);
    await screen.findByText("connected");

    fireEvent.click(screen.getByRole("button", { name: /Refresh/ }));

    await waitFor(() => expect(statusMock).toHaveBeenCalledTimes(2));
  });

  it("switches between all five tabs", async () => {
    render(<App />);
    await screen.findByText("sandboxes view");

    fireEvent.click(screen.getByRole("button", { name: /Policy/ }));
    expect(screen.getByText("policy view")).toBeTruthy();
    expect(screen.queryByText("sandboxes view")).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: /Approvals/ }));
    expect(screen.getByText("approvals view")).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: /Activity/ }));
    expect(screen.getByText("activity view")).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: /Settings/ }));
    expect(screen.getByText("settings view")).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: /Sandboxes/ }));
    expect(screen.getByText("sandboxes view")).toBeTruthy();
  });
});
