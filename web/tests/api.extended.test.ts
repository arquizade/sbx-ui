import { afterEach, describe, expect, it, vi } from "vite-plus/test";
import { ApiError, api } from "../src/api";
import type { CreateEvent } from "../src/api";

function fakeResponse(body: string, status = 200): Response {
  return {
    ok: status >= 200 && status < 300,
    status,
    text: async () => body,
  } as unknown as Response;
}

function streamResponse(chunks: string[], status = 200): Response {
  const encoder = new TextEncoder();
  const stream = new ReadableStream({
    start(controller) {
      for (const chunk of chunks) controller.enqueue(encoder.encode(chunk));
      controller.close();
    },
  });
  return {
    ok: status >= 200 && status < 300,
    status,
    body: stream,
    text: async () => "",
  } as unknown as Response;
}

function stubFetch(response: Response) {
  const mock = vi.fn<(input: string, init?: RequestInit) => Promise<Response>>(
    async () => response,
  );
  vi.stubGlobal("fetch", mock);
  return mock;
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("create sandbox stream", () => {
  it("reports output, done and default fields", async () => {
    const events: CreateEvent[] = [];
    stubFetch(
      streamResponse([
        ": comment\n",
        'event: output\ndata: {"stream":"stdout","data":"hello\\n"}\n\n',
        "event: output\ndata: {}\n\n",
        'event: done\ndata: {"name":"created"}\n\n',
        "event: done\ndata: {}\n\n",
        'event: message\ndata: {"ignored":true}\n\n',
        "event: empty\n\n",
      ]),
    );

    await api.createSandbox({ agent: "shell", workspace: "", name: "fallback" }, (event) =>
      events.push(event),
    );

    expect(events).toEqual([
      { type: "output", stream: "stdout", data: "hello\n" },
      { type: "output", stream: "stdout", data: "" },
      { type: "done", name: "created" },
      { type: "done", name: "fallback" },
    ]);
  });

  it("surfaces an error event after consuming the stream", async () => {
    const events: CreateEvent[] = [];
    stubFetch(streamResponse(['event: error\ndata: {"error":"bad agent","kind":"create"}\n\n']));

    await expect(
      api.createSandbox({ agent: "shell", workspace: "", name: "" }, (event) => events.push(event)),
    ).rejects.toMatchObject({ message: "bad agent", kind: "create", status: 200 });
    expect(events[0]).toEqual({ type: "error", error: "bad agent", kind: "create" });
  });

  it("uses the default create error when the error event is empty", async () => {
    stubFetch(streamResponse(["event: error\ndata: {}\n\n"]));
    await expect(
      api.createSandbox({ agent: "shell", workspace: "", name: "" }, () => {}),
    ).rejects.toThrow("create failed");
  });

  it("rejects malformed event JSON", async () => {
    stubFetch(streamResponse(["event: output\ndata: nope\n\n"]));
    const err = await api
      .createSandbox({ agent: "shell", workspace: "", name: "" }, () => {})
      .then(
        () => null,
        (e: unknown) => e,
      );
    expect(err).toBeInstanceOf(ApiError);
    expect((err as ApiError).message).toBe("invalid stream event");
  });

  it("rejects an HTTP error and a missing body", async () => {
    stubFetch(fakeResponse('{"error":"nope","kind":"bad"}', 422));
    await expect(
      api.createSandbox({ agent: "shell", workspace: "", name: "" }, () => {}),
    ).rejects.toMatchObject({ message: "nope", kind: "bad", status: 422 });

    stubFetch(fakeResponse("", 200));
    await expect(
      api.createSandbox({ agent: "shell", workspace: "", name: "" }, () => {}),
    ).rejects.toThrow("streaming response unavailable");
  });
});

describe("new request endpoints", () => {
  it("posts policy allow and deny decisions", async () => {
    const fetchMock = stubFetch(fakeResponse('{"ok":true}'));
    await api.addPolicyRule("deny", "demo", ["a:443"]);
    const [path, init] = fetchMock.mock.calls[0]!;
    expect(path).toBe("/api/policy/deny");
    expect(init?.method).toBe("POST");
    if (typeof init?.body !== "string") throw new Error("body must be a string");
    expect(JSON.parse(init.body)).toEqual({ sandbox: "demo", hosts: ["a:443"] });
  });

  it("encodes policy check query parameters", async () => {
    const fetchMock = stubFetch(fakeResponse('{"result":"Denied"}'));
    await api.checkPolicy("api.example.com:443", "a b");
    expect(fetchMock.mock.calls[0]?.[0]).toBe(
      "/api/policy/check?target=api.example.com%3A443&sandbox=a+b",
    );
  });

  it("lists, inspects and responds to approvals", async () => {
    const fetchMock = stubFetch(fakeResponse('{"approvals":[]}'));
    await api.approvals();
    expect(fetchMock.mock.calls[0]?.[0]).toBe("/api/approvals");

    await api.inspectApproval("network:abc");
    expect(fetchMock.mock.calls[1]?.[0]).toBe("/api/approvals/network%3Aabc");

    await api.respondApproval("network:abc", "allow");
    const [path, init] = fetchMock.mock.calls[2]!;
    expect(path).toBe("/api/approvals/network%3Aabc/respond");
    expect(init?.method).toBe("POST");
    if (typeof init?.body !== "string") throw new Error("body must be a string");
    expect(JSON.parse(init.body)).toEqual({ option: "allow" });
  });

  it("posts interactive run", async () => {
    const fetchMock = stubFetch(fakeResponse('{"ok":true}'));
    await api.runSandbox("a b");
    const [path, init] = fetchMock.mock.calls[0]!;
    expect(path).toBe("/api/sandboxes/a%20b/run");
    expect(init?.method).toBe("POST");
  });
});
