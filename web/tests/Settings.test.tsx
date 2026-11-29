import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";
import type { Settings } from "../src/api";

const { getSettingsMock, saveSettingsMock } = vi.hoisted(() => ({
  getSettingsMock: vi.fn(),
  saveSettingsMock: vi.fn(),
}));

vi.mock("../src/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../src/api")>();
  return {
    ...actual,
    api: { ...actual.api, getSettings: getSettingsMock, saveSettings: saveSettingsMock },
  };
});

import SettingsView from "../src/views/Settings";

const LOADED = {
  settings: { binary: "sbx", cloud: false, timeoutSeconds: 15 } satisfies Settings,
  path: "/tmp/sbx-ui/settings.json",
  uiVersion: "0.1.0",
};

beforeEach(() => {
  getSettingsMock.mockReset().mockResolvedValue(LOADED);
  saveSettingsMock.mockReset().mockResolvedValue(LOADED);
});

afterEach(cleanup);

describe("Settings view", () => {
  it("renders the loaded settings, path and version", async () => {
    render(<SettingsView />);

    const binary = (await screen.findByDisplayValue("sbx")) as HTMLInputElement;
    expect(binary.placeholder).toBe("sbx");
    expect(screen.getByDisplayValue("15")).toBeTruthy();
    expect(screen.getByText("/tmp/sbx-ui/settings.json")).toBeTruthy();
    expect(screen.getByText("v0.1.0")).toBeTruthy();
  });

  it("edits every field and saves once", async () => {
    render(<SettingsView />);
    const binary = (await screen.findByDisplayValue("sbx")) as HTMLInputElement;

    fireEvent.change(binary, { target: { value: "/opt/bin/sbx" } });
    fireEvent.change(screen.getByDisplayValue("15"), { target: { value: "42" } });
    fireEvent.click(screen.getByRole("checkbox"));

    fireEvent.click(screen.getByRole("button", { name: "Save settings" }));

    await waitFor(() => expect(saveSettingsMock).toHaveBeenCalledTimes(1));
    expect(saveSettingsMock).toHaveBeenCalledWith({
      binary: "/opt/bin/sbx",
      cloud: true,
      timeoutSeconds: 42,
    });
    // The body swaps to "Saving…" while in flight and back afterwards.
    expect(await screen.findByRole("button", { name: "Save settings" })).toBeTruthy();
  });

  it("treats an emptied timeout as zero rather than NaN", async () => {
    render(<SettingsView />);
    const timeout = (await screen.findByDisplayValue("15")) as HTMLInputElement;

    fireEvent.change(timeout, { target: { value: "" } });
    expect(timeout.value).toBe("0");
  });

  it("surfaces a save error as a message", async () => {
    saveSettingsMock.mockRejectedValue(new Error("timeoutSeconds must be between 1 and 300"));

    render(<SettingsView />);
    await screen.findByDisplayValue("sbx");

    fireEvent.click(screen.getByRole("button", { name: "Save settings" }));

    expect(await screen.findByText("timeoutSeconds must be between 1 and 300")).toBeTruthy();
  });

  it("stringifies a non-Error rejection", async () => {
    saveSettingsMock.mockRejectedValue("plain string failure");

    render(<SettingsView />);
    await screen.findByDisplayValue("sbx");

    fireEvent.click(screen.getByRole("button", { name: "Save settings" }));

    expect(await screen.findByText("plain string failure")).toBeTruthy();
  });

  it("discards edits back to the loaded values", async () => {
    render(<SettingsView />);
    const binary = (await screen.findByDisplayValue("sbx")) as HTMLInputElement;

    fireEvent.change(binary, { target: { value: "/somewhere/else" } });
    expect(binary.value).toBe("/somewhere/else");

    fireEvent.click(screen.getByRole("button", { name: "Discard changes" }));

    expect((screen.getByDisplayValue("sbx") as HTMLInputElement).value).toBe("sbx");
  });

  it("shows a save timestamp after a successful save", async () => {
    render(<SettingsView />);
    await screen.findByDisplayValue("sbx");

    fireEvent.click(screen.getByRole("button", { name: "Save settings" }));

    expect(await screen.findByText(/Saved at/)).toBeTruthy();
    // reload() refetches the stored settings.
    await waitFor(() => expect(getSettingsMock).toHaveBeenCalledTimes(2));
  });

  it("falls back to dashes when the server omits path and version", async () => {
    getSettingsMock.mockResolvedValue({
      settings: { binary: "", cloud: false, timeoutSeconds: 15 },
      path: "",
      uiVersion: "",
    });

    render(<SettingsView />);
    await screen.findByDisplayValue("15");

    expect(screen.getAllByText("—").length).toBe(2);
  });

  it("shows an error box when loading fails", async () => {
    getSettingsMock.mockReset();
    getSettingsMock
      .mockRejectedValueOnce(new Error("settings file unreadable"))
      .mockResolvedValue(LOADED);

    render(<SettingsView />);

    expect(await screen.findByText("settings file unreadable")).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "Retry" }));

    await waitFor(() => expect(screen.getByDisplayValue("sbx")).toBeTruthy());
  });
});
