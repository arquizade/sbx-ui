import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

const { activityMock } = vi.hoisted(() => ({ activityMock: vi.fn() }));

vi.mock("../src/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../src/api")>();
  return { ...actual, api: { ...actual.api, activity: activityMock } };
});

import Activity from "../src/views/Activity";

const circular: Record<string, unknown> = { label: "loop" };
circular.self = circular;

const BLOCKED = [
  {
    host: "evil.example.com",
    attempts: 3,
    blocked: true,
    meta: { reason: "deny" },
    emptyField: null,
    blankField: "",
    emptyList: [],
    undefinedField: undefined,
  },
  { nothing: null, blank: "" },
];

const ALLOWED = [{ host: "claude.com", sandbox: "demo" }];

beforeEach(() => {
  activityMock.mockReset();
  activityMock.mockResolvedValue({
    blocked: BLOCKED,
    allowed: ALLOWED,
    fetchedAt: "2026-11-29T17:55:00Z",
  });
});

afterEach(cleanup);

describe("Activity view", () => {
  it("opens on blocked and renders entries generically", async () => {
    render(<Activity />);

    expect(await screen.findByText("evil.example.com")).toBeTruthy();
    expect(screen.getByText("denied connections")).toBeTruthy();
    // Scalars and objects each render through renderValue.
    expect(screen.getByText("3")).toBeTruthy();
    expect(screen.getByText("true")).toBeTruthy();
    expect(screen.getByText('{"reason":"deny"}')).toBeTruthy();
    // Falsy fields are dropped rather than printed as blanks.
    expect(screen.queryByText("emptyField")).toBeNull();
    expect(screen.queryByText("blankField")).toBeNull();
    expect(screen.queryByText("emptyList")).toBeNull();
    // An entry whose fields are all empty still occupies a row.
    expect(screen.getByText("Empty entry")).toBeTruthy();
  });

  it("renders a circular value as unserializable instead of throwing", async () => {
    activityMock.mockResolvedValue({
      blocked: [{ loop: circular }],
      allowed: [],
      fetchedAt: "2026-11-29T17:55:00Z",
    });

    render(<Activity />);

    expect(await screen.findByText("[unserializable]")).toBeTruthy();
  });

  it("switches to the allowed tab", async () => {
    render(<Activity />);
    await screen.findByText("evil.example.com");

    fireEvent.click(screen.getByRole("button", { name: /allowed/ }));

    expect(screen.getByText("permitted connections")).toBeTruthy();
    expect(screen.getByText("claude.com")).toBeTruthy();
    expect(screen.queryByText("evil.example.com")).toBeNull();
  });

  it("explains an empty blocked list", async () => {
    activityMock.mockResolvedValue({
      blocked: [],
      allowed: [],
      fetchedAt: "2026-11-29T17:55:00Z",
    });

    render(<Activity />);

    expect(await screen.findByText(/No blocked connections recorded/)).toBeTruthy();
  });

  it("explains an empty allowed list", async () => {
    activityMock.mockResolvedValue({
      blocked: [],
      allowed: [],
      fetchedAt: "2026-11-29T17:55:00Z",
    });

    render(<Activity />);
    await screen.findByText(/No blocked connections recorded/);

    fireEvent.click(screen.getByRole("button", { name: /allowed/ }));

    expect(screen.getByText(/No permitted connections recorded yet/)).toBeTruthy();
  });

  it("shows an error box when the CLI call fails", async () => {
    activityMock.mockRejectedValueOnce(new Error("sbx policy log failed")).mockResolvedValue({
      blocked: [],
      allowed: [],
      fetchedAt: "2026-11-29T17:55:00Z",
    });

    render(<Activity />);

    expect(await screen.findByText("sbx policy log failed")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    await waitFor(() => expect(activityMock).toHaveBeenCalledTimes(2));
  });
});
