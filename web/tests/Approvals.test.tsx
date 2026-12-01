import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";
import type { Approval } from "../src/api";

const { approvalsMock, inspectMock, respondMock } = vi.hoisted(() => ({
  approvalsMock: vi.fn(),
  inspectMock: vi.fn(),
  respondMock: vi.fn(),
}));

vi.mock("../src/api", () => ({
  api: {
    approvals: approvalsMock,
    inspectApproval: inspectMock,
    respondApproval: respondMock,
  },
  when: () => "Nov 29, 2026",
}));

import Approvals from "../src/views/Approvals";

const APPROVAL: Approval = {
  id: "network:abc",
  sandbox_name: "demo",
  title: "viteplus.dev:443",
  detail: "no matching allow rule",
  created_at: "2026-11-29T19:36:07Z",
  options: [
    { id: "allow", label: "Allow" },
    { id: "dismiss", label: "Dismiss" },
  ],
};

function respond(approvals: Approval[]) {
  return Promise.resolve({ approvals, fetchedAt: "2026-11-29T19:36:07Z" });
}

beforeEach(() => {
  approvalsMock.mockReset().mockImplementation(() => respond([APPROVAL]));
  inspectMock.mockReset().mockResolvedValue({ inspection: "protocol: TCP" });
  respondMock.mockReset().mockResolvedValue({ ok: true });
});

afterEach(cleanup);

async function renderApprovals() {
  render(<Approvals />);
  await screen.findByText("viteplus.dev:443");
}

describe("Approvals view", () => {
  it("lists approvals and inspects one", async () => {
    await renderApprovals();

    expect(screen.getByText("network:abc")).toBeTruthy();
    expect(screen.getByText("no matching allow rule")).toBeTruthy();
    expect(screen.getByText(/1 pending/)).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "Inspect network:abc" }));
    expect(await screen.findByText("protocol: TCP")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Close" }));
    expect(screen.queryByText("protocol: TCP")).toBeNull();
  });

  it("responds with an offered option and reloads", async () => {
    await renderApprovals();

    fireEvent.click(screen.getByRole("button", { name: "Allow network:abc" }));

    await waitFor(() => expect(respondMock).toHaveBeenCalledWith("network:abc", "allow"));
    await waitFor(() => expect(approvalsMock).toHaveBeenCalledTimes(2));
  });

  it("shows the empty state", async () => {
    approvalsMock.mockImplementation(() => respond([]));
    render(<Approvals />);
    expect(await screen.findByText(/No pending approvals/)).toBeTruthy();
  });

  it("shows load failures and retries", async () => {
    approvalsMock.mockReset().mockRejectedValueOnce(new Error("approval daemon down"));
    approvalsMock.mockImplementation(() => respond([APPROVAL]));

    render(<Approvals />);
    expect(await screen.findByText("approval daemon down")).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    await waitFor(() => expect(screen.getByText("viteplus.dev:443")).toBeTruthy());
  });

  it("reports inspect and respond failures, including non-Errors", async () => {
    inspectMock.mockRejectedValueOnce(new Error("inspect failed"));
    await renderApprovals();
    fireEvent.click(screen.getByRole("button", { name: "Inspect network:abc" }));
    expect(await screen.findByText("inspect failed")).toBeTruthy();

    respondMock.mockRejectedValueOnce("plain respond failure");
    fireEvent.click(screen.getByRole("button", { name: "Allow network:abc" }));
    expect(await screen.findByText("plain respond failure")).toBeTruthy();

    respondMock.mockRejectedValueOnce(new Error("respond failed"));
    fireEvent.click(screen.getByRole("button", { name: "Dismiss network:abc" }));
    expect(await screen.findByText("respond failed")).toBeTruthy();
  });

  it("renders fallbacks for an approval with no title, sandbox, detail or options", async () => {
    approvalsMock.mockImplementation(() =>
      respond([
        {
          id: "network:blank",
          sandbox_name: "",
          title: "",
          detail: "",
          created_at: "",
          options: [{ id: "allow", label: "" }],
        },
      ]),
    );

    render(<Approvals />);
    await screen.findByText("network:blank");
    expect(screen.getAllByText("—").length).toBe(2);
    expect(screen.getByText("allow")).toBeTruthy();
  });
});
