package webtest

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"testing"

	"sbx-ui/internal/sbx"
)

// TestAPIShapeMatchesFrontendFixtures keeps the Go response structs and the
// TypeScript types in web/src/api.ts from drifting apart.
//
// The JSON files in web/src/fixtures are the shared contract. This test drives
// the real handlers and asserts they emit exactly the key paths those fixtures
// declare. web/tests/contract.test.ts asserts the TypeScript types declare the
// same keys. Adding a field on one side alone fails one of the two tests.
func TestAPIShapeMatchesFrontendFixtures(t *testing.T) {
	const sandboxJSON = `[{"name":"demo","id":"62ee6ae4","agent":"shell","status":"running",` +
		`"last_used_at":"2026-11-16T22:13:35Z","mounts":["/a:/a"],"workspaces":["/a"],` +
		`"created_at":"2026-11-08T00:00:25Z"}]`

	const ruleJSON = `{"rules":[{"id":"r-1","name":"default-ai-services",` +
		`"policy_id":"default","scope":"global","applies_to":"all",` +
		`"resource_type":"network","decision":"allow","resources":["claude.com:443"],` +
		`"origin":"built-in","layer":"default","status":"active","editable":false,` +
		`"provenance":{"created_via":"default"},"actions":["net:connect:tcp"]}]}`

	const activityJSON = `{"allowed":[{"host":"claude.com","sandbox":"demo"}],"blocked":[]}`

	cases := []struct {
		fixture string
		stdout  string
		path    string
		code    int
	}{
		{fixture: "status", stdout: "sbx version v0.54.1 3df896d", path: "/api/status", code: 200},
		{fixture: "sandboxes", stdout: sandboxJSON, path: "/api/sandboxes", code: 200},
		{fixture: "policy", stdout: ruleJSON, path: "/api/policy", code: 200},
		{fixture: "activity", stdout: activityJSON, path: "/api/activity", code: 200},
		{fixture: "settings", path: "/api/settings", code: 200},
		{fixture: "error", path: "/api/nope", code: 404},
	}

	for _, tc := range cases {
		t.Run(tc.fixture, func(t *testing.T) {
			srv := mustServer(t, fakeRunner{stdout: tc.stdout})
			rec := get(t, srv, tc.path)
			if rec.Code != tc.code {
				t.Fatalf("GET %s = %d, want %d; body %s", tc.path, rec.Code, tc.code, rec.Body)
			}

			got := keyPaths(t, rec.Body.Bytes())
			want := keyPaths(t, readFixture(t, tc.fixture))

			if !slices.Equal(got, want) {
				t.Fatalf("response shape drifted from web/src/fixtures/%s.json\n got: %v\nwant: %v",
					tc.fixture, got, want)
			}
		})
	}
}

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	// tests/go/web -> repository root -> web/src/fixtures
	path := filepath.Join("..", "..", "..", "web", "src", "fixtures", name+".json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture %s: %v", path, err)
	}
	return data
}

// keyPaths lists every JSON path in a document ("settings.binary",
// "sandboxes[].name", ...). Comparing paths rather than bytes keeps the check
// about shape: values may change, fields may not.
func keyPaths(t *testing.T, data []byte) []string {
	t.Helper()
	var doc any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("decode JSON: %v\n%s", err, data)
	}

	set := map[string]bool{}
	walkKeys(doc, "", set)

	paths := make([]string, 0, len(set))
	for p := range set {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	return paths
}

func walkKeys(node any, prefix string, out map[string]bool) {
	switch value := node.(type) {
	case map[string]any:
		for key, child := range value {
			path := key
			if prefix != "" {
				path = prefix + "." + key
			}
			out[path] = true
			walkKeys(child, path, out)
		}
	case []any:
		for _, child := range value {
			walkKeys(child, prefix+"[]", out)
		}
	}
}

// Keep the sbx import used even if the fixture cases change shape.
var _ = context.Background
var _ = sbx.Result{}
