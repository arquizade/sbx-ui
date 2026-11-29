import { describe, expect, it } from "vite-plus/test";
import type { Rule, Sandbox, Settings, Status } from "../src/api";
import activityFixture from "../src/fixtures/activity.json";
import errorFixture from "../src/fixtures/error.json";
import policyFixture from "../src/fixtures/policy.json";
import sandboxesFixture from "../src/fixtures/sandboxes.json";
import settingsFixture from "../src/fixtures/settings.json";
import statusFixture from "../src/fixtures/status.json";

/**
 * The other half of the contract. internal/web/contract_test.go drives the real
 * handlers and asserts they emit exactly the keys in src/fixtures/*.json; this
 * file asserts the TypeScript types declare those same keys. Change one side
 * of the API without the other and one of the two tests fails.
 */

// Record<keyof T, true> is the compile-time half: add a field to a type in
// api.ts and tsc fails here until it is listed below.
const STATUS_KEYS: Record<keyof Status, true> = {
  ok: true,
  uiVersion: true,
  version: true,
  binary: true,
  cloud: true,
  settingsPath: true,
  error: true,
  kind: true,
  checkedAt: true,
};

const SANDBOX_KEYS: Record<keyof Sandbox, true> = {
  name: true,
  id: true,
  agent: true,
  status: true,
  last_used_at: true,
  mounts: true,
  workspaces: true,
  created_at: true,
};

const RULE_KEYS: Record<keyof Rule, true> = {
  id: true,
  name: true,
  policy_id: true,
  scope: true,
  applies_to: true,
  resource_type: true,
  decision: true,
  resources: true,
  origin: true,
  layer: true,
  status: true,
  editable: true,
  provenance: true,
  actions: true,
};

const SETTINGS_KEYS: Record<keyof Settings, true> = {
  binary: true,
  cloud: true,
  timeoutSeconds: true,
};

const sorted = (value: object): string[] => Object.keys(value).sort();

/** Keys present in a fixture that the TypeScript type does not declare. */
const unknownKeys = (fixture: object, declared: object): string[] =>
  Object.keys(fixture).filter((key) => !(key in declared));

describe("response type contract", () => {
  it("status.json uses only fields Status declares", () => {
    // version, error and kind are omitempty in Go, so a payload need not carry
    // every optional key; it may never carry one the type does not know.
    expect(unknownKeys(statusFixture, STATUS_KEYS)).toEqual([]);

    for (const required of ["ok", "uiVersion", "binary", "cloud", "settingsPath", "checkedAt"]) {
      expect(statusFixture).toHaveProperty(required);
    }
  });

  it("sandboxes.json matches the sandbox list payload", () => {
    expect(sorted(sandboxesFixture)).toEqual(["count", "fetchedAt", "sandboxes"]);
    expect(sorted(sandboxesFixture.sandboxes[0])).toEqual(sorted(SANDBOX_KEYS));
  });

  it("policy.json matches the rule list payload", () => {
    expect(sorted(policyFixture)).toEqual(["fetchedAt", "rules"]);

    const rule = policyFixture.rules[0];
    expect(sorted(rule)).toEqual(sorted(RULE_KEYS));
    expect(sorted(rule.provenance)).toEqual(["created_via"]);
  });

  it("activity.json matches the activity payload", () => {
    expect(sorted(activityFixture)).toEqual(["allowed", "blocked", "fetchedAt"]);
  });

  it("settings.json matches the settings payload", () => {
    expect(sorted(settingsFixture)).toEqual(["path", "settings", "uiVersion"]);
    expect(sorted(settingsFixture.settings)).toEqual(sorted(SETTINGS_KEYS));
  });

  it("error.json matches the error payload", () => {
    expect(sorted(errorFixture)).toEqual(["error", "kind"]);
  });
});
